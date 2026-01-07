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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	accessv1alpha1 "github.com/ssubedir/kubesherpa-operator/api/v1alpha1"
)

var _ = Describe("Expedition Controller", func() {
	Context("When reconciling a resource", func() {
		const resourceName = "test-resource"

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: "default",
		}
		expedition := &accessv1alpha1.Expedition{}

		BeforeEach(func() {
			By("creating a KubeSherpa resource for the cluster")
			kubesherpa := &accessv1alpha1.KubeSherpa{}
			err := k8sClient.Get(ctx, types.NamespacedName{Name: "test-kubesherpa", Namespace: "default"}, kubesherpa)
			if err != nil && errors.IsNotFound(err) {
				kubesherpaResource := &accessv1alpha1.KubeSherpa{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test-kubesherpa",
						Namespace: "default",
					},
					Spec: accessv1alpha1.KubeSherpaSpec{
						DbHost:            "postgres-service",
						DbPort:            5432,
						DbName:            "postgres",
						AdminSecretRef:    "pg-admin-creds",
						MaxDuration:       "4h",
						AllowedNamespaces: []string{"default"},
					},
				}
				Expect(k8sClient.Create(ctx, kubesherpaResource)).To(Succeed())
			}

			By("creating the custom resource for the Kind Expedition")
			err = k8sClient.Get(ctx, typeNamespacedName, expedition)
			if err != nil && errors.IsNotFound(err) {
				resource := &accessv1alpha1.Expedition{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: "default",
					},
					Spec: accessv1alpha1.ExpeditionSpec{
						KubeSherpaRef: "test-kubesherpa",
						Image:         "postgres:alpine",
						TTL:           "1h",
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			resource := &accessv1alpha1.Expedition{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleanup the specific resource instance Expedition")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})
		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")
			controllerReconciler := &ExpeditionReconciler{
				Client:   k8sClient,
				Scheme:   k8sClient.Scheme(),
				Recorder: record.NewFakeRecorder(100),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			By("Verifying that reconciliation completed and status was updated")
			updatedResource := &accessv1alpha1.Expedition{}
			err = k8sClient.Get(ctx, typeNamespacedName, updatedResource)
			Expect(err).NotTo(HaveOccurred())
			Expect(updatedResource.Status.Conditions).NotTo(BeEmpty())
		})
	})
})
