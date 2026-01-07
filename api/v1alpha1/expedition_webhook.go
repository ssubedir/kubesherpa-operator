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
)

// log is for logging in this package.
var expeditionlog = logf.Log.WithName("expedition-resource")

// SetupWebhookWithManager will setup the manager to manage the webhooks.
func (r *Expedition) SetupWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(r).
		WithValidator(r).
		WithDefaulter(r).
		Complete()
}

// +kubebuilder:webhook:path=/mutate-access-kubesherpa-io-v1alpha1-expedition,mutating=true,failurePolicy=fail,sideEffects=None,groups=access.kubesherpa.io,resources=expeditions,verbs=create;update,versions=v1alpha1,name=mexpedition.kb.io,admissionReviewVersions=v1

var _ webhook.CustomDefaulter = &Expedition{}

// Default implements webhook.CustomDefaulter so a webhook will be registered for the type.
func (r *Expedition) Default(ctx context.Context, obj runtime.Object) error {
	expedition, ok := obj.(*Expedition)
	if !ok {
		return fmt.Errorf("expected an Expedition object but got %T", obj)
	}

	expeditionlog.Info("default", "name", expedition.Name)

	// Note: Default image will be set by the Expedition controller based on KubeSherpa's DbType

	// Set default command if not specified
	if len(expedition.Spec.Command) == 0 {
		expedition.Spec.Command = []string{"sleep", "infinity"}
		expeditionlog.Info("setting default command", "command", expedition.Spec.Command)
	}

	// Set default TTL if not specified
	if expedition.Spec.TTL == "" {
		expedition.Spec.TTL = "1h"
		expeditionlog.Info("setting default TTL", "ttl", expedition.Spec.TTL)
	}

	return nil
}

// +kubebuilder:webhook:path=/validate-access-kubesherpa-io-v1alpha1-expedition,mutating=false,failurePolicy=fail,sideEffects=None,groups=access.kubesherpa.io,resources=expeditions,verbs=create;update,versions=v1alpha1,name=vexpedition.kb.io,admissionReviewVersions=v1

var _ webhook.CustomValidator = &Expedition{}

// ValidateCreate implements webhook.CustomValidator so a webhook will be registered for the type.
func (r *Expedition) ValidateCreate(ctx context.Context, obj runtime.Object) (admission.Warnings, error) {
	expedition, ok := obj.(*Expedition)
	if !ok {
		return nil, fmt.Errorf("expected an Expedition object but got %T", obj)
	}

	expeditionlog.Info("validate create", "name", expedition.Name)

	return r.validateExpedition(expedition)
}

// ValidateUpdate implements webhook.CustomValidator so a webhook will be registered for the type.
func (r *Expedition) ValidateUpdate(ctx context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	expedition, ok := newObj.(*Expedition)
	if !ok {
		return nil, fmt.Errorf("expected an Expedition object but got %T", newObj)
	}

	expeditionlog.Info("validate update", "name", expedition.Name)

	return r.validateExpedition(expedition)
}

// ValidateDelete implements webhook.CustomValidator so a webhook will be registered for the type.
func (r *Expedition) ValidateDelete(ctx context.Context, obj runtime.Object) (admission.Warnings, error) {
	expedition, ok := obj.(*Expedition)
	if !ok {
		return nil, fmt.Errorf("expected an Expedition object but got %T", obj)
	}

	expeditionlog.Info("validate delete", "name", expedition.Name)

	// No validation needed for delete
	return nil, nil
}

// validateExpedition validates Expedition resource.
func (r *Expedition) validateExpedition(expedition *Expedition) (admission.Warnings, error) {
	var warnings admission.Warnings

	// Validate KubeSherpaRef is present
	if expedition.Spec.KubeSherpaRef == "" {
		return nil, fmt.Errorf("kubesherpaRef is required")
	}

	// Validate TTL format
	if expedition.Spec.TTL != "" {
		_, err := time.ParseDuration(expedition.Spec.TTL)
		if err != nil {
			return nil, fmt.Errorf("invalid TTL format %q: must be a valid Go duration (e.g., '1h', '30m'): %w", expedition.Spec.TTL, err)
		}
	}

	// Warn if no image is specified
	if expedition.Spec.Image == "" {
		warnings = append(warnings, "no image specified; default image will be based on KubeSherpa's dbType")
	}

	return warnings, nil
}
