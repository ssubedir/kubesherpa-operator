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

package v1alpha1

import (
	"context"
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/ssubedir/kubesherpa-operator/internal/database/providerfactory"
)

// log is for logging in this package.
var kubesherpalog = logf.Log.WithName("kubesherpa-resource")

// SetupWebhookWithManager will setup the manager to manage the webhooks.
func (r *KubeSherpa) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(r).
		WithValidator(r).
		WithDefaulter(r).
		Complete()
}

// +kubebuilder:webhook:path=/mutate-access-kubesherpa-io-v1alpha1-kubesherpa,mutating=true,failurePolicy=fail,sideEffects=None,groups=access.kubesherpa.io,resources=kubesherpas,verbs=create;update,versions=v1alpha1,name=mkubesherpa.kb.io,admissionReviewVersions=v1

var _ webhook.CustomDefaulter = &KubeSherpa{}

// Default implements webhook.CustomDefaulter so a webhook will be registered for the type.
func (r *KubeSherpa) Default(ctx context.Context, obj runtime.Object) error {
	kubesherpa, ok := obj.(*KubeSherpa)
	if !ok {
		return fmt.Errorf("expected a KubeSherpa object but got %T", obj)
	}

	kubesherpalog.Info("default", "name", kubesherpa.Name)

	// Set default database type to postgres
	if kubesherpa.Spec.DbType == "" {
		kubesherpa.Spec.DbType = "postgres"
		kubesherpalog.Info("setting default DbType", "dbType", kubesherpa.Spec.DbType)
	}

	// Get provider for database-specific defaults
	dbProvider, err := providerfactory.GetProvider(kubesherpa.Spec.DbType)
	if err != nil {
		kubesherpalog.Error(err, "failed to get database provider for defaults")
		return nil
	}

	// Set default port if not specified
	if kubesherpa.Spec.DbPort == 0 {
		kubesherpa.Spec.DbPort = dbProvider.GetDefaultPort()
		kubesherpalog.Info("setting default DbPort", "port", kubesherpa.Spec.DbPort)
	}

	// Set default database name if not specified
	if kubesherpa.Spec.DbName == "" {
		kubesherpa.Spec.DbName = dbProvider.GetDefaultDatabase()
		kubesherpalog.Info("setting default DbName", "dbName", kubesherpa.Spec.DbName)
	}

	// Set default max duration if not specified
	if kubesherpa.Spec.MaxDuration == "" {
		kubesherpa.Spec.MaxDuration = "4h"
		kubesherpalog.Info("setting default MaxDuration", "maxDuration", kubesherpa.Spec.MaxDuration)
	}

	// Set default TLS mode to disable for backward compatibility
	if kubesherpa.Spec.TLSMode == "" {
		kubesherpa.Spec.TLSMode = "disable"
		kubesherpalog.Info("setting default TLSMode", "tlsMode", kubesherpa.Spec.TLSMode)
	}

	return nil
}

// +kubebuilder:webhook:path=/validate-access-kubesherpa-io-v1alpha1-kubesherpa,mutating=false,failurePolicy=fail,sideEffects=None,groups=access.kubesherpa.io,resources=kubesherpas,verbs=create;update,versions=v1alpha1,name=vkubesherpa.kb.io,admissionReviewVersions=v1

var _ webhook.CustomValidator = &KubeSherpa{}

// ValidateCreate implements webhook.CustomValidator so a webhook will be registered for the type.
func (r *KubeSherpa) ValidateCreate(ctx context.Context, obj runtime.Object) (admission.Warnings, error) {
	kubesherpa, ok := obj.(*KubeSherpa)
	if !ok {
		return nil, fmt.Errorf("expected a KubeSherpa object but got %T", obj)
	}

	kubesherpalog.Info("validate create", "name", kubesherpa.Name)

	return r.validateKubeSherpa(kubesherpa)
}

// ValidateUpdate implements webhook.CustomValidator so a webhook will be registered for the type.
func (r *KubeSherpa) ValidateUpdate(ctx context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	kubesherpa, ok := newObj.(*KubeSherpa)
	if !ok {
		return nil, fmt.Errorf("expected a KubeSherpa object but got %T", newObj)
	}

	kubesherpalog.Info("validate update", "name", kubesherpa.Name)

	return r.validateKubeSherpa(kubesherpa)
}

// ValidateDelete implements webhook.CustomValidator so a webhook will be registered for the type.
func (r *KubeSherpa) ValidateDelete(ctx context.Context, obj runtime.Object) (admission.Warnings, error) {
	kubesherpa, ok := obj.(*KubeSherpa)
	if !ok {
		return nil, fmt.Errorf("expected a KubeSherpa object but got %T", obj)
	}

	kubesherpalog.Info("validate delete", "name", kubesherpa.Name)

	// No validation needed for delete
	return nil, nil
}

// validateKubeSherpa validates the KubeSherpa resource.
func (r *KubeSherpa) validateKubeSherpa(kubesherpa *KubeSherpa) (admission.Warnings, error) {
	var warnings admission.Warnings

	// Validate database type
	_, err := providerfactory.GetProvider(kubesherpa.Spec.DbType)
	if err != nil {
		return nil, fmt.Errorf("invalid dbType: %w", err)
	}

	// Validate required fields
	if kubesherpa.Spec.DbHost == "" {
		return nil, fmt.Errorf("dbHost is required and cannot be empty")
	}

	if kubesherpa.Spec.AdminSecretRef == "" {
		return nil, fmt.Errorf("adminSecretRef is required and cannot be empty")
	}

	// Validate port range
	if kubesherpa.Spec.DbPort < 1 || kubesherpa.Spec.DbPort > 65535 {
		return nil, fmt.Errorf("dbPort must be between 1 and 65535, got %d", kubesherpa.Spec.DbPort)
	}

	// Validate MaxDuration format if provided
	if kubesherpa.Spec.MaxDuration != "" {
		_, err := time.ParseDuration(kubesherpa.Spec.MaxDuration)
		if err != nil {
			return nil, fmt.Errorf("invalid maxDuration format %q: must be a valid Go duration (e.g., '4h', '30m'): %w", kubesherpa.Spec.MaxDuration, err)
		}
	}

	// Require explicit dbName for MySQL
	if kubesherpa.Spec.DbType == "mysql" && kubesherpa.Spec.DbName == "" {
		return nil, fmt.Errorf("dbName is required for MySQL databases and cannot be empty")
	}

	// Validate TLS mode using provider
	dbProvider, _ := providerfactory.GetProvider(kubesherpa.Spec.DbType)
	if kubesherpa.Spec.TLSMode != "" {
		if err := dbProvider.ValidateTLSMode(kubesherpa.Spec.TLSMode); err != nil {
			return nil, err
		}
	}

	// Validate CA cert secret ref when required
	if (kubesherpa.Spec.TLSMode == "verify-ca" || kubesherpa.Spec.TLSMode == "verify-full") && kubesherpa.Spec.CACertSecretRef == "" {
		return nil, fmt.Errorf("caCertSecretRef is required when tlsMode is '%s'", kubesherpa.Spec.TLSMode)
	}

	// Warn if CA cert provided with insecure mode
	if kubesherpa.Spec.CACertSecretRef != "" && (kubesherpa.Spec.TLSMode == "" || kubesherpa.Spec.TLSMode == "disable" || kubesherpa.Spec.TLSMode == "false" || kubesherpa.Spec.TLSMode == "allow") {
		warnings = append(warnings, "caCertSecretRef is provided but tlsMode is set to %q; CA certificate may not be used", kubesherpa.Spec.TLSMode)
	}

	// Validate client cert secret ref when provided
	if kubesherpa.Spec.ClientCertSecretRef != "" {
		var insecureModes []string
		if kubesherpa.Spec.DbType == "postgres" {
			insecureModes = []string{"", "disable", "allow", "prefer"}
		} else if kubesherpa.Spec.DbType == "mysql" {
			insecureModes = []string{"", "false", "disable", "allow"}
		}

		for _, mode := range insecureModes {
			if kubesherpa.Spec.TLSMode == mode {
				warnings = append(warnings, "clientCertSecretRef is provided but tlsMode is set to %q; client authentication may not work", kubesherpa.Spec.TLSMode)
				break
			}
		}
	}

	// Warn if no allowed namespaces are specified
	if len(kubesherpa.Spec.AllowedNamespaces) == 0 {
		warnings = append(warnings, "no allowedNamespaces specified; expeditions from all namespaces will be allowed")
	}

	return warnings, nil
}
