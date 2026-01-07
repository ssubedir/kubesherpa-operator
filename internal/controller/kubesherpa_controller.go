/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"

	"database/sql"
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/tools/record"

	accessv1alpha1 "github.com/ssubedir/kubesherpa-operator/api/v1alpha1"
	"github.com/ssubedir/kubesherpa-operator/internal/database"
	"github.com/ssubedir/kubesherpa-operator/internal/database/provider"
	"github.com/ssubedir/kubesherpa-operator/internal/database/providerfactory"

	_ "github.com/lib/pq"
)

// KubeSherpaReconciler reconciles a KubeSherpa object
type KubeSherpaReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
}

// +kubebuilder:rbac:groups=access.kubesherpa.io,resources=kubesherpas,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=access.kubesherpa.io,resources=kubesherpas/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=access.kubesherpa.io,resources=kubesherpas/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=secrets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=access.kubesherpa.io,resources=expeditions,verbs=get;list;watch;update;patch

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.21.0/pkg/reconcile
func (r *KubeSherpaReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	// 1. Define a variable to hold the data we fetch
	sherpa := &accessv1alpha1.KubeSherpa{}
	// Note: We expect the request to be for the KubeSherpa object itself.
	// But if we are watching Expeditions, mapFunc should map to the KubeSherpa instance.
	// Since KubeSherpa is a singleton (virtually), we might need to find IT if req is not it.
	// Or we just get "the" KubeSherpa instance regardless of req.
	// Let's stick to: we look up what was requested. If MapFunc maps keys to the KubeSherpa resource, then req.NamespacedName is correct.

	err := r.Get(ctx, req.NamespacedName, sherpa)
	if err != nil {
		if errors.IsNotFound(err) {
			// Request object not found, could have been deleted after reconcile request.
			// Owned objects are automatically garbage collected. For additional cleanup logic use finalizers.
			// Return and don't requeue
			log.Info("KubeSherpa resource not found. Ignoring since object must be deleted")
			return ctrl.Result{}, nil
		}
		// Error reading the object - requeue the request.
		log.Error(err, "Failed to get KubeSherpa")
		return ctrl.Result{}, err
	}

	// Get database provider
	dbProvider, err := providerfactory.GetProvider(sherpa.Spec.DbType)
	if err != nil {
		log.Error(err, "Failed to get database provider")
		return ctrl.Result{}, err
	}

	dbProvider.ImportDriver()

	// 3. Log the Spec fields
	// We use key-value pairs here for structured logging, which is easier to search later.
	log.Info("KubeSherpa Configuration Found",
		"Name", sherpa.Name,
		"DbHost", sherpa.Spec.DbHost,
		"DbPort", sherpa.Spec.DbPort,
		"DbName", sherpa.Spec.DbName,
		"AdminSecretRef", sherpa.Spec.AdminSecretRef,
		"MaxDuration", sherpa.Spec.MaxDuration,
		"AllowedNamespaces", sherpa.Spec.AllowedNamespaces,
	)

	// Fetch the Secret
	secretName := sherpa.Spec.AdminSecretRef

	// 4. Test Database Connection

	// Default condition: Unknown
	conditionType := "DatabaseConnected"
	status := metav1.ConditionFalse
	reason := "ConnectionPending"
	message := "Database connection has not been attempted yet"
	var db *sql.DB

	if secretName != "" {
		secret := &corev1.Secret{}
		err = r.Get(ctx, types.NamespacedName{Name: secretName, Namespace: sherpa.Namespace}, secret)
		if err != nil {
			log.Error(err, "Failed to get Admin Secret for DB connection", "SecretName", secretName)
			reason = "SecretNotFound"
			message = fmt.Sprintf("Failed to get secret %s: %v", secretName, err)
		} else {
			// Extract credentials
			username := string(secret.Data["username"])
			password := string(secret.Data["password"])

			if username == "" || password == "" {
				reason = "InvalidSecret"
				message = "Secret is missing username or password keys"
			} else {
				// Determine TLS mode
				tlsMode := sherpa.Spec.TLSMode
				if tlsMode == "" {
					tlsMode = dbProvider.GetDefaultTLSMode()
				}

				// Fetch CA certificate if specified
				var caCertPath string
				tlsError := false
				if sherpa.Spec.CACertSecretRef != "" {
					caSecret := &corev1.Secret{}
					err = r.Get(ctx, types.NamespacedName{Name: sherpa.Spec.CACertSecretRef, Namespace: sherpa.Namespace}, caSecret)
					if err != nil {
						log.Error(err, "Failed to get CA Secret for TLS", "SecretName", sherpa.Spec.CACertSecretRef)
						reason = "CASecretNotFound"
						message = fmt.Sprintf("Failed to get CA secret %s: %v", sherpa.Spec.CACertSecretRef, err)
						tlsError = true
					} else {
						caCert := caSecret.Data["ca.crt"]
						if len(caCert) == 0 {
							reason = "InvalidCASecret"
							message = "CA Secret is missing ca.crt key"
							tlsError = true
						} else {
							caCertPath, err = writeTempFile(caCert, "ca.crt")
							if err != nil {
								log.Error(err, "Failed to write CA certificate to temp file")
								reason = "TempFileError"
								message = fmt.Sprintf("Failed to write CA certificate: %v", err)
								tlsError = true
							}
						}
					}
				}

				// Fetch client certificate if specified
				var clientCertPath, clientKeyPath string
				if sherpa.Spec.ClientCertSecretRef != "" && !tlsError {
					clientSecret := &corev1.Secret{}
					err = r.Get(ctx, types.NamespacedName{Name: sherpa.Spec.ClientCertSecretRef, Namespace: sherpa.Namespace}, clientSecret)
					if err != nil {
						log.Error(err, "Failed to get Client Cert Secret for TLS", "SecretName", sherpa.Spec.ClientCertSecretRef)
						reason = "ClientCertSecretNotFound"
						message = fmt.Sprintf("Failed to get client cert secret %s: %v", sherpa.Spec.ClientCertSecretRef, err)
						tlsError = true
					} else {
						clientCert := clientSecret.Data["tls.crt"]
						clientKey := clientSecret.Data["tls.key"]
						if len(clientCert) == 0 || len(clientKey) == 0 {
							reason = "InvalidClientCertSecret"
							message = "Client Cert Secret is missing tls.crt or tls.key key"
							tlsError = true
						} else {
							clientCertPath, err = writeTempFile(clientCert, "client.crt")
							if err != nil {
								log.Error(err, "Failed to write client certificate to temp file")
								reason = "TempFileError"
								message = fmt.Sprintf("Failed to write client certificate: %v", err)
								tlsError = true
							}
							clientKeyPath, err = writeTempFile(clientKey, "client.key")
							if err != nil {
								log.Error(err, "Failed to write client key to temp file")
								reason = "TempFileError"
								message = fmt.Sprintf("Failed to write client key: %v", err)
								tlsError = true
							}
						}
					}
				}

				if !tlsError {
					// Construct connection string
					dbName := sherpa.Spec.DbName
					if dbName == "" {
						dbName = dbProvider.GetDefaultDatabase()
					}

					connStr := dbProvider.BuildConnectionString(database.ConnectionConfig{
						Host:           sherpa.Spec.DbHost,
						Port:           sherpa.Spec.DbPort,
						Username:       username,
						Password:       password,
						DbName:         dbName,
						TLSMode:        tlsMode,
						CACertPath:     caCertPath,
						ClientCertPath: clientCertPath,
						ClientKeyPath:  clientKeyPath,
					})

					db, err = sql.Open(dbProvider.GetDriverName(), connStr)
					if err != nil {
						log.Error(err, "Failed to open DB driver")
						reason = "DriverError"
						message = fmt.Sprintf("Failed to open driver: %v", err)
					} else {
						// We do NOT defer db.Close() here because we might need it for User Creation
						// Instead we will close it at the end of function or if we return early

						// Ping with timeout
						ctxTimeout, cancel := context.WithTimeout(ctx, 5*time.Second)

						err = db.PingContext(ctxTimeout)
						cancel() // Cancel context immediately after ping

						if err != nil {
							log.Error(err, "Failed to ping database")
							reason = "ConnectionFailed"
							message = fmt.Sprintf("Failed to ping database: %v", err)
							r.Recorder.Event(sherpa, corev1.EventTypeWarning, "DatabaseConnectionFailed", message)
							db.Close()
							db = nil
						} else {
							log.Info("Successfully connected to database!")
							status = metav1.ConditionTrue
							reason = "Connected"
							message = "Successfully connected to the database"
							r.Recorder.Event(sherpa, corev1.EventTypeNormal, "DatabaseConnected", message)
						}
					}
				}
			}
		}
	} else {
		reason = "SecretNotSpecified"
		message = "adminSecretRef is empty"
	}

	// 5. Update Status
	r.updateStatus(ctx, sherpa, conditionType, status, reason, message)

	// =========================================================================================
	//  EXPEDITION MANAGEMENT (DB User Provisioning & Cleanup)
	// =========================================================================================

	if db != nil {
		defer db.Close()
		r.reconcileExpeditions(ctx, db, sherpa, dbProvider)
	}

	return ctrl.Result{}, nil
}

func (r *KubeSherpaReconciler) updateStatus(ctx context.Context, sherpa *accessv1alpha1.KubeSherpa, conditionType string, status metav1.ConditionStatus, reason, message string) {
	newCondition := metav1.Condition{
		Type:               conditionType,
		Status:             status,
		LastTransitionTime: metav1.Now(),
		Reason:             reason,
		Message:            message,
		ObservedGeneration: sherpa.Generation,
	}

	updated := false
	for i, cond := range sherpa.Status.Conditions {
		if cond.Type == conditionType {
			if cond.Status != newCondition.Status || cond.Reason != newCondition.Reason || cond.Message != newCondition.Message {
				sherpa.Status.Conditions[i] = newCondition
			}
			updated = true
			break
		}
	}
	if !updated {
		sherpa.Status.Conditions = append(sherpa.Status.Conditions, newCondition)
	}

	if err := r.Status().Update(ctx, sherpa); err != nil {
		// Just log error, don't break flow
		// log.Error(err, "Failed to update KubeSherpa status")
	}
}

// reconcileExpeditions handles creating and revoking DB users for Expeditions
func (r *KubeSherpaReconciler) reconcileExpeditions(ctx context.Context, db *sql.DB, sherpa *accessv1alpha1.KubeSherpa, dbProvider provider.DatabaseProvider) {
	log := logf.FromContext(ctx)

	var expList accessv1alpha1.ExpeditionList
	if err := r.List(ctx, &expList); err != nil {
		log.Error(err, "Failed to list Expeditions")
		return
	}

	finalizerName := "access.kubesherpa.io/finalizer"

	for _, exp := range expList.Items {
		// Skip Expeditions that don't reference this KubeSherpa
		if exp.Spec.KubeSherpaRef != sherpa.Name {
			continue
		}

		// Skip Expeditions in different namespaces
		if exp.Namespace != sherpa.Namespace {
			continue
		}
		// 1. Handle Deletion (Cleanup)
		if !exp.ObjectMeta.DeletionTimestamp.IsZero() {
			if containsString(exp.ObjectMeta.Finalizers, finalizerName) {
				log.Info("Revoking DB user for", "Expedition", exp.Name)
				// Revoke User
				if exp.Status.DbUsername != "" {
					// Drop owned objects first to clear dependencies
					// Note: DROP OWNED fails if user doesn't exist, so we ignore that specific error or check existence.
					// But simplified: TRY DROP OWNED -> Ignore error -> DROP USER
					// Actually, checking existence is cleaner.

					// 1. Drop Owned Objects/Privileges in current DB
					// This prevents "cannot be dropped because some objects depend on it"
					_ = dbProvider.DropUserOwnedObjects(ctx, db, exp.Status.DbUsername)

					// 2. Drop User
					err := dbProvider.DropUser(ctx, db, exp.Status.DbUsername)
					if err != nil {
						log.Error(err, "Failed to drop user", "user", exp.Status.DbUsername)
						r.Recorder.Event(&exp, corev1.EventTypeWarning, "CleanupFailed", fmt.Sprintf("Failed to drop DB user %s: %v", exp.Status.DbUsername, err))
						// Verify if user exists? If error is "user does not exist", ignore.
						// For now, retry on error? Or just log and proceed?
						// Let's retry by NOT removing finalizer if critical error.
						// But "DROP IF EXISTS" handles non-existence.
						// If other error (connection lost), we should probably retry (return).
						continue
					}
					r.Recorder.Event(&exp, corev1.EventTypeNormal, "AccessRevoked", fmt.Sprintf("DB user %s dropped", exp.Status.DbUsername))
				}

				// Remove Finalizer
				exp.ObjectMeta.Finalizers = removeString(exp.ObjectMeta.Finalizers, finalizerName)
				if err := r.Update(ctx, &exp); err != nil {
					log.Error(err, "Failed to remove finalizer", "Expedition", exp.Name)
				}
			}
			continue
		}

		// 2. Add Finalizer if missing
		if !containsString(exp.ObjectMeta.Finalizers, finalizerName) {
			exp.ObjectMeta.Finalizers = append(exp.ObjectMeta.Finalizers, finalizerName)
			if err := r.Update(ctx, &exp); err != nil {
				log.Error(err, "Failed to add finalizer", "Expedition", exp.Name)
				continue
			}
			// Fetch again in next loop/reconcile to prevent conflict?
			// Update modifies object, so we are good for next steps if we rely on in-memory?
			// But ObjectMeta ResourceVersion changed.
			continue
		}

		// 3. Handle Provisioning
		// Check if validated successfully
		validated := false
		for _, cond := range exp.Status.Conditions {
			if cond.Type == "Ready" && cond.Reason == "ValidationSucceeded" {
				validated = true
				break
			}
		}

		if validated && exp.Status.DbUsername == "" {
			log.Info("Provisioning DB user for", "Expedition", exp.Name)
			// Generate credentials
			// Use UID suffix for uniqueness
			uidSuffix := string(exp.UID)
			if len(uidSuffix) > 8 {
				uidSuffix = uidSuffix[:8]
			}

			// Username max length varies by DB (Postgres 63, MySQL 32).
			// Format: exp_<safeName>_<uidSuffix>
			maxLen := dbProvider.GetMaxUsernameLength()
			fixedLen := 4 + 1 + len(uidSuffix) // "exp_" + "_" + uidSuffix
			allowedNameLen := maxLen - fixedLen

			safeName := exp.Name
			if allowedNameLen < 1 {
				// Should not happen with current limits, but for safety:
				safeName = ""
			} else if len(safeName) > allowedNameLen {
				safeName = safeName[:allowedNameLen]
			}

			username := "exp_"
			if safeName != "" {
				username += safeName + "_"
			}
			username += uidSuffix

			password, err := generateRandomPassword(16)
			if err != nil {
				log.Error(err, "Failed to generate password")
				continue
			}

			dur, _ := time.ParseDuration(exp.Spec.TTL)
			expiry := time.Now().Add(dur)

			err = dbProvider.CreateUser(ctx, db, username, password, expiry)
			if err != nil {
				log.Error(err, "Failed to create DB user", "user", username)
				continue
			}

			dbName := sherpa.Spec.DbName
			if dbName == "" {
				dbName = dbProvider.GetDefaultDatabase()
			}
			err = dbProvider.GrantPrivileges(ctx, db, username, dbName)
			if err != nil {
				log.Error(err, "Failed to grant connect", "user", username)
			}

			// Create Secret
			// Name: expedition-<name>-<suffix>-creds
			secretName := fmt.Sprintf("expedition-%s-%s-creds", exp.Name, uidSuffix)
			newSecret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      secretName,
					Namespace: exp.Namespace,
					OwnerReferences: []metav1.OwnerReference{
						{
							APIVersion: exp.APIVersion,
							Kind:       exp.Kind,
							Name:       exp.Name,
							UID:        exp.UID,
							// BlockOwnerDeletion? Controller?
						},
					},
				},
				StringData: map[string]string{
					"username": username,
					"password": password,
					"host":     sherpa.Spec.DbHost,
					"port":     fmt.Sprintf("%d", sherpa.Spec.DbPort),
					"dbname":   dbName,
				},
				Type: corev1.SecretTypeOpaque,
			}
			if err := r.Create(ctx, newSecret); err != nil {
				if !errors.IsAlreadyExists(err) {
					log.Error(err, "Failed to create Secret", "Secret", secretName)
					continue
				}
			}

			// Update Status
			exp.Status.DbUsername = username
			exp.Status.ExpiresAt = metav1.NewTime(time.Now().Add(dur))
			// exp.Status.PodName = secretName // REMOVED to avoid confusion. Expedition Controller sets PodName.

			if err := r.Status().Update(ctx, &exp); err != nil {
				log.Error(err, "Failed to update Expedition status")
			} else {
				r.Recorder.Event(&exp, corev1.EventTypeNormal, "UserProvisioned", fmt.Sprintf("DB user %s created", username))
			}
		}
	}
}

// Helpers
func containsString(slice []string, s string) bool {
	for _, item := range slice {
		if item == s {
			return true
		}
	}
	return false
}

func removeString(slice []string, s string) []string {
	result := []string{}
	for _, item := range slice {
		if item == s {
			continue
		}
		result = append(result, item)
	}
	return result
}

func generateRandomPassword(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil // Hex is safe, length*2 chars
}

func writeTempFile(data []byte, name string) (string, error) {
	tmpFile, err := os.CreateTemp("", name+"-")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %w", err)
	}
	defer tmpFile.Close()

	if _, err := tmpFile.Write(data); err != nil {
		os.Remove(tmpFile.Name())
		return "", fmt.Errorf("failed to write temp file: %w", err)
	}

	return tmpFile.Name(), nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *KubeSherpaReconciler) SetupWithManager(mgr ctrl.Manager) error {
	r.Recorder = mgr.GetEventRecorderFor("kubesherpa-controller")
	return ctrl.NewControllerManagedBy(mgr).
		For(&accessv1alpha1.KubeSherpa{}).
		Named("kubesherpa").
		Watches(
			&accessv1alpha1.Expedition{},
			handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, o client.Object) []reconcile.Request {
				// Map Expedition change to the referenced KubeSherpa only
				var requests []reconcile.Request
				exp, ok := o.(*accessv1alpha1.Expedition)
				if !ok {
					return nil
				}

				// If the Expedition doesn't have a KubeSherpaRef, skip
				if exp.Spec.KubeSherpaRef == "" {
					return nil
				}

				// Check if the referenced KubeSherpa exists
				var sherpa accessv1alpha1.KubeSherpa
				sherpaName := types.NamespacedName{
					Name:      exp.Spec.KubeSherpaRef,
					Namespace: exp.Namespace,
				}

				if err := r.Get(ctx, sherpaName, &sherpa); err != nil {
					// KubeSherpa doesn't exist or error, don't enqueue
					return nil
				}

				// Enqueue request for the referenced KubeSherpa
				requests = append(requests, reconcile.Request{
					NamespacedName: sherpaName,
				})

				return requests
			}),
		).
		Complete(r)
}
