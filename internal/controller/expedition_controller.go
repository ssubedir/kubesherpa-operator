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
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	accessv1alpha1 "github.com/ssubedir/kubesherpa-operator/api/v1alpha1"
	"github.com/ssubedir/kubesherpa-operator/internal/database"
	"github.com/ssubedir/kubesherpa-operator/internal/database/provider"
	"github.com/ssubedir/kubesherpa-operator/internal/database/providerfactory"
)

// ExpeditionReconciler reconciles a Expedition object
type ExpeditionReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder record.EventRecorder
}

// +kubebuilder:rbac:groups=access.kubesherpa.io,resources=expeditions,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=access.kubesherpa.io,resources=expeditions/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=access.kubesherpa.io,resources=expeditions/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;create;update;patch;delete

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.21.0/pkg/reconcile
func (r *ExpeditionReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {

	_ = logf.FromContext(ctx)

	log := log.FromContext(ctx)

	requeueAfter := time.Duration(0)

	// 1. Create a variable to hold the data
	var expedition accessv1alpha1.Expedition

	// 2. Fetch the Expedition instance from Kubernetes
	if err := r.Get(ctx, req.NamespacedName, &expedition); err != nil {
		// If the resource is not found, it might have been deleted.
		// We can ignore this error.
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	// 3. Log the Spec fields
	// We use the logger to print structured data
	log.Info("⛰️  New Expedition Requested!",
		"Name", expedition.Name,
		"Image", expedition.Spec.Image,
		"TTL", expedition.Spec.TTL,
	)

	// Check if this is the first reconciliation (no status conditions)
	if len(expedition.Status.Conditions) == 0 {
		r.Recorder.Event(&expedition, corev1.EventTypeNormal, "ExpeditionCreated", fmt.Sprintf("New expedition requested: %s", expedition.Name))
	}

	// 3a. TTL Enforcement
	if !expedition.Status.ExpiresAt.IsZero() {
		if time.Now().After(expedition.Status.ExpiresAt.Time) {
			log.Info("Access Expired, deleting Expedition", "Name", expedition.Name)
			r.Recorder.Event(&expedition, corev1.EventTypeNormal, "AccessExpired", fmt.Sprintf("TTL reached for %s, revoking access", expedition.Name))
			if err := r.Delete(ctx, &expedition); err != nil {
				log.Error(err, "Failed to delete expired Expedition")
				return ctrl.Result{}, err
			}
			return ctrl.Result{}, nil
		}
		// Calculate requeueAfter but don't return yet
		remaining := time.Until(expedition.Status.ExpiresAt.Time)
		if remaining < time.Minute {
			requeueAfter = remaining
		} else {
			requeueAfter = time.Minute
		}
	}

	// 4. Fetch the referenced KubeSherpa instance
	var kubesherpa accessv1alpha1.KubeSherpa
	kubesherpaName := types.NamespacedName{
		Name:      expedition.Spec.KubeSherpaRef,
		Namespace: expedition.Namespace,
	}

	if err := r.Get(ctx, kubesherpaName, &kubesherpa); err != nil {
		log.Error(err, "Failed to get KubeSherpa resource", "name", expedition.Spec.KubeSherpaRef, "namespace", expedition.Namespace)
		r.Recorder.Event(&expedition, corev1.EventTypeWarning, "ValidationFailed", fmt.Sprintf("KubeSherpa %s not found in namespace %s", expedition.Spec.KubeSherpaRef, expedition.Namespace))
		_ = r.updateStatus(ctx, &expedition, metav1.ConditionFalse, "KubeSherpaNotFound", fmt.Sprintf("Referenced KubeSherpa %s not found", expedition.Spec.KubeSherpaRef))
		return ctrl.Result{}, fmt.Errorf("kubesherpa %s not found in namespace %s", expedition.Spec.KubeSherpaRef, expedition.Namespace)
	}

	log.Info("Referenced KubeSherpa found", "name", kubesherpa.Name, "namespace", kubesherpa.Namespace)

	var dbProvider provider.DatabaseProvider
	dbProvider, dbProviderErr := providerfactory.GetProvider(kubesherpa.Spec.DbType)
	if dbProviderErr != nil {
		log.Error(dbProviderErr, "Failed to get database provider")
		return ctrl.Result{}, dbProviderErr
	}

	// 5. Validate Namespace
	allowed := false
	if len(kubesherpa.Spec.AllowedNamespaces) == 0 {
		allowed = true // If empty, all namespaces are allowed (or deny all? defaulting to allow as per common pattern, but let's assume explicit list usually means restriction. If list is strictly required, logic flips. Based on "Optional: List of namespaces" comment, empty likely means ANY or NONE. Let's assume ANY for now unless "Optional" implies "All if empty" or "None if empty". Actually, "Optional: List of namespaces allowed" usually implies if set, only these. If not set, maybe all?  Let's stick to: if list is not empty, check. If empty, allow all.)
		allowed = true
	} else {
		for _, ns := range kubesherpa.Spec.AllowedNamespaces {
			if ns == expedition.Namespace {
				allowed = true
				break
			}
		}
	}

	if !allowed {
		err := fmt.Errorf("namespace %q is not in the allowed list", expedition.Namespace)
		log.Error(err, "Validation failed")
		r.Recorder.Event(&expedition, corev1.EventTypeWarning, "ValidationFailed", fmt.Sprintf("Namespace %s not allowed", expedition.Namespace))
		_ = r.updateStatus(ctx, &expedition, metav1.ConditionFalse, "NamespaceNotAllowed", err.Error())
		return ctrl.Result{}, nil // Do not retry, user error
	}

	// 6. Validate TTL against MaxDuration
	// TTL format is validated by admission webhook, so ParseDuration should not fail.
	// MaxDuration format is also validated by webhook, but we still need to compare at runtime.
	if expedition.Spec.TTL != "" && kubesherpa.Spec.MaxDuration != "" {
		ttl, _ := time.ParseDuration(expedition.Spec.TTL) // Format validated by webhook
		maxDuration, err := time.ParseDuration(kubesherpa.Spec.MaxDuration)
		if err != nil {
			// This shouldn't happen if KubeSherpa was created after webhook was enabled
			log.Error(err, "Invalid MaxDuration format in KubeSherpa - may have been created before webhooks were enabled")
			_ = r.updateStatus(ctx, &expedition, metav1.ConditionFalse, "InvalidConfiguration", "Invalid duration format in KubeSherpa configuration")
			return ctrl.Result{}, nil
		}

		if ttl > maxDuration {
			err := fmt.Errorf("requested TTL %s exceeds max duration %s", expedition.Spec.TTL, kubesherpa.Spec.MaxDuration)
			log.Error(err, "Validation failed")
			r.Recorder.Event(&expedition, corev1.EventTypeWarning, "ValidationFailed", fmt.Sprintf("TTL %s exceeds max duration %s", expedition.Spec.TTL, kubesherpa.Spec.MaxDuration))
			_ = r.updateStatus(ctx, &expedition, metav1.ConditionFalse, "TTLExceeded", err.Error())
			return ctrl.Result{}, nil // User error
		}
	}

	// Validation Succeeded
	if err := r.updateStatus(ctx, &expedition, metav1.ConditionUnknown, "ValidationSucceeded", "Validation checks passed"); err != nil {
		return ctrl.Result{}, err
	}

	// 7. Check for DbUsername (Wait for KubeSherpa controller)
	if expedition.Status.DbUsername == "" {
		log.Info("Waiting for KubeSherpa to provision DB user...")
		// We don't need to Requeue explicitly because the KubeSherpa controller
		// will update the Expedition status, triggering a new reconciliation.
		return ctrl.Result{}, nil
	}

	// 8. Ensure Bastion Pod Exists
	// Use UID suffix for uniqueness
	uidSuffix := string(expedition.UID)
	if len(uidSuffix) > 8 {
		uidSuffix = uidSuffix[:8]
	}
	podName := fmt.Sprintf("expedition-%s-%s", expedition.Name, uidSuffix)
	foundPod := &corev1.Pod{}
	err := r.Get(ctx, types.NamespacedName{Name: podName, Namespace: expedition.Namespace}, foundPod)

	if err != nil && errors.IsNotFound(err) {
		// Create Pod
		log.Info("Creating Bastion Pod", "PodName", podName)

		// Define environment variables from Secret
		// Secret name must match what KubeSherpa generated
		secretName := fmt.Sprintf("expedition-%s-%s-creds", expedition.Name, uidSuffix)
		// Note: We assume KubeSherpa created this secret.
		// Ideally we should check if secret exists, but Pod creation will just fail/retry if not.

		image := expedition.Spec.Image
		if image == "" {
			image = dbProvider.GetDefaultImage()
		}

		cmd := expedition.Spec.Command
		if len(cmd) == 0 {
			cmd = []string{"sleep", "infinity"}
		}

		tlsConfig := database.TLSConfig{}
		if kubesherpa.Spec.CACertSecretRef != "" {
			tlsConfig.CACertPath = "/var/run/secrets/ca-cert/ca.crt"
		}
		if kubesherpa.Spec.ClientCertSecretRef != "" {
			tlsConfig.ClientCertPath = "/var/run/secrets/client-cert/tls.crt"
			tlsConfig.ClientKeyPath = "/var/run/secrets/client-cert/tls.key"
		}

		envVars := dbProvider.GetEnvVars(secretName, kubesherpa.Spec.TLSMode, tlsConfig)

		volumes := []corev1.Volume{}
		volumeMounts := []corev1.VolumeMount{}

		if kubesherpa.Spec.CACertSecretRef != "" {
			caCertVolumeName := "ca-cert"
			volumes = append(volumes, corev1.Volume{
				Name: caCertVolumeName,
				VolumeSource: corev1.VolumeSource{
					Secret: &corev1.SecretVolumeSource{
						SecretName: kubesherpa.Spec.CACertSecretRef,
					},
				},
			})
			volumeMounts = append(volumeMounts, corev1.VolumeMount{
				Name:      caCertVolumeName,
				MountPath: "/var/run/secrets/ca-cert",
				ReadOnly:  true,
			})
		}

		if kubesherpa.Spec.ClientCertSecretRef != "" {
			clientCertVolumeName := "client-cert"
			volumes = append(volumes, corev1.Volume{
				Name: clientCertVolumeName,
				VolumeSource: corev1.VolumeSource{
					Secret: &corev1.SecretVolumeSource{
						SecretName: kubesherpa.Spec.ClientCertSecretRef,
					},
				},
			})
			volumeMounts = append(volumeMounts, corev1.VolumeMount{
				Name:      clientCertVolumeName,
				MountPath: "/var/run/secrets/client-cert",
				ReadOnly:  true,
			})
		}

		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      podName,
				Namespace: expedition.Namespace,
				Labels: map[string]string{
					"app.kubernetes.io/name": "expedition-bastion",
					"expedition":             expedition.Name,
				},
			},
			Spec: corev1.PodSpec{
				Volumes: volumes,
				Containers: []corev1.Container{
					{
						Name:         "bastion",
						Image:        image,
						Command:      cmd,
						Env:          envVars,
						VolumeMounts: volumeMounts,
					},
				},
				RestartPolicy: corev1.RestartPolicyOnFailure,
			},
		}

		// Set Controller Reference
		if err := ctrl.SetControllerReference(&expedition, pod, r.Scheme); err != nil {
			log.Error(err, "Failed to set controller reference")
			return ctrl.Result{}, err
		}

		if err := r.Create(ctx, pod); err != nil {
			log.Error(err, "Failed to create Bastion Pod")
			return ctrl.Result{}, err
		}

		r.Recorder.Event(&expedition, corev1.EventTypeNormal, "PodCreated", fmt.Sprintf("Bastion pod %s deployed", podName))

		// Requeue to check status
		return ctrl.Result{Requeue: true}, nil

	} else if err != nil {
		log.Error(err, "Failed to get Pod")
		return ctrl.Result{}, err
	}

	// 9. Update Status
	needsUpdate := false
	if expedition.Status.PodName != podName {
		expedition.Status.PodName = podName
		needsUpdate = true
	}

	// Check Pod Phase
	phase := "Pending"
	if foundPod.Status.Phase == corev1.PodRunning {
		phase = "Active"
		// If using Conditions, update Validated/Ready?
		// _ = r.updateStatus(ctx, &expedition, metav1.ConditionTrue, "Ready", "Bastion Pod is running")
	}

	if expedition.Status.Phase != phase {
		expedition.Status.Phase = phase
		needsUpdate = true
	}

	if needsUpdate {
		if err := r.Status().Update(ctx, &expedition); err != nil {
			log.Error(err, "Failed to update Expedition status")
			return ctrl.Result{}, err
		}
	}

	return ctrl.Result{RequeueAfter: requeueAfter}, nil
}

func (r *ExpeditionReconciler) updateStatus(ctx context.Context, expedition *accessv1alpha1.Expedition, status metav1.ConditionStatus, reason, message string) error {
	meta.SetStatusCondition(&expedition.Status.Conditions, metav1.Condition{
		Type:    "Ready",
		Status:  status,
		Reason:  reason,
		Message: message,
	})
	return r.Status().Update(ctx, expedition)
}

// SetupWithManager sets up the controller with the Manager.
func (r *ExpeditionReconciler) SetupWithManager(mgr ctrl.Manager) error {
	r.Recorder = mgr.GetEventRecorderFor("expedition-controller")
	return ctrl.NewControllerManagedBy(mgr).
		For(&accessv1alpha1.Expedition{}).
		Named("expedition").
		Complete(r)
}
