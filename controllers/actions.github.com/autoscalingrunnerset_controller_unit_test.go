/*
Copyright 2026 The actions-runner-controller authors.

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

package actionsgithubcom

import (
	"testing"

	"github.com/actions/actions-runner-controller/apis/actions.github.com/v1alpha1"
	"github.com/actions/scaleset"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestAutoscalingListenersEqualTreatsNilAndEmptyAsEquivalent(t *testing.T) {
	current := &v1alpha1.AutoscalingListener{
		Spec: v1alpha1.AutoscalingListenerSpec{
			ImagePullSecrets: nil,
			Template: &corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: nil},
				Spec: corev1.PodSpec{
					NodeSelector: nil,
					Tolerations:  nil,
					Containers: []corev1.Container{{
						Name:    "listener",
						Command: nil,
						Args:    nil,
						Env:     nil,
					}},
				},
			},
		},
	}
	desired := current.DeepCopy()
	desired.Labels = map[string]string{}
	desired.Annotations = map[string]string{}
	desired.Spec.ImagePullSecrets = []corev1.LocalObjectReference{}
	desired.Spec.Template.Labels = map[string]string{}
	desired.Spec.Template.Spec.NodeSelector = map[string]string{}
	desired.Spec.Template.Spec.Tolerations = []corev1.Toleration{}
	desired.Spec.Template.Spec.Containers[0].Command = []string{}
	desired.Spec.Template.Spec.Containers[0].Args = []string{}
	desired.Spec.Template.Spec.Containers[0].Env = []corev1.EnvVar{}

	if !autoscalingListenersEqual(current, desired) {
		t.Fatal("expected API-normalized nil and desired empty listener fields to be equivalent")
	}
}

func TestDesiredAutoscalingListenerUsesConfiguredImagePullSecrets(t *testing.T) {
	cache := NewResourceCache()
	reconciler := &AutoscalingRunnerSetReconciler{
		ControllerNamespace:                           "arc-systems",
		DefaultRunnerScaleSetListenerImage:            "example.com/arc:latest",
		DefaultRunnerScaleSetListenerImagePullSecrets: []string{"artifactory-devhub-cloud"},
		ResourceBuilder: ResourceBuilder{
			ResourceCache: &cache,
		},
	}
	runnerSet := &v1alpha1.AutoscalingRunnerSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "runner-set",
			Namespace: "runner-set-namespace",
			UID:       "runner-set-uid",
			Annotations: map[string]string{
				runnerScaleSetIDAnnotationKey: "123",
			},
		},
		Spec: v1alpha1.AutoscalingRunnerSetSpec{
			GitHubConfigUrl: "https://github.com/example",
		},
	}
	ephemeralRunnerSet := &v1alpha1.EphemeralRunnerSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "runner-set",
			Namespace: "runner-set-namespace",
			UID:       "ephemeral-runner-set-uid",
		},
	}

	listener, err := reconciler.desiredAutoscalingListener(runnerSet, ephemeralRunnerSet)
	if err != nil {
		t.Fatalf("failed to build desired listener: %v", err)
	}

	want := []corev1.LocalObjectReference{{Name: "artifactory-devhub-cloud"}}
	if len(listener.Spec.ImagePullSecrets) != len(want) || listener.Spec.ImagePullSecrets[0] != want[0] {
		t.Fatalf("imagePullSecrets = %#v, want %#v", listener.Spec.ImagePullSecrets, want)
	}
}

func TestEphemeralRunnerSpecsEqualTreatsAPINormalizedEmptyFieldsAsEquivalent(t *testing.T) {
	current := v1alpha1.EphemeralRunnerSpec{
		PodTemplateSpec: corev1.PodTemplateSpec{
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{{
					Name:      "runner",
					Resources: corev1.ResourceRequirements{},
				}},
			},
		},
	}
	desired := current.DeepCopy()
	desired.Spec.NodeSelector = map[string]string{}
	desired.Spec.Tolerations = []corev1.Toleration{}
	desired.Spec.Containers[0].Args = []string{}
	desired.Spec.Containers[0].Env = []corev1.EnvVar{}
	desired.Spec.Containers[0].Resources.Limits = corev1.ResourceList{}
	desired.Spec.Containers[0].Resources.Requests = corev1.ResourceList{}

	if !ephemeralRunnerSpecsEqual(current, *desired) {
		t.Fatal("expected API-normalized nil and desired empty runner fields to be equivalent")
	}

	desired.Spec.Containers[0].Image = "example.com/runner:new"
	if ephemeralRunnerSpecsEqual(current, *desired) {
		t.Fatal("expected a material runner image change to be detected")
	}
}

func TestEphemeralRunnerSetMetadataEqualPreservesForeignMetadataAndIntegrityHash(t *testing.T) {
	reconciler := &AutoscalingRunnerSetReconciler{}
	current := &v1alpha1.EphemeralRunnerSet{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				"app":                 "runner-set",
				"example.com/foreign": "preserved",
			},
			Annotations: map[string]string{
				annotationKeyIntegrityHash: "api-normalized-hash",
				"example.com/annotation":   "value",
				"example.com/foreign":      "preserved",
			},
		},
		Spec: v1alpha1.EphemeralRunnerSetSpec{
			EphemeralRunnerMetadata: &v1alpha1.ResourceMeta{},
		},
	}
	desired := current.DeepCopy()
	delete(desired.Labels, "example.com/foreign")
	delete(desired.Annotations, "example.com/foreign")
	desired.Annotations[annotationKeyIntegrityHash] = "helm-template-hash"
	desired.Spec.EphemeralRunnerMetadata = &v1alpha1.ResourceMeta{
		Labels:      map[string]string{},
		Annotations: map[string]string{},
	}

	if !reconciler.ephemeralRunnerSetMetadataEqual(current, desired) {
		t.Fatal("expected foreign metadata, controller-owned integrity hash, and empty normalization to be ignored")
	}

	desired.Annotations["example.com/annotation"] = "changed"
	if reconciler.ephemeralRunnerSetMetadataEqual(current, desired) {
		t.Fatal("expected a desired annotation change to be detected")
	}
}

func TestRunnerScaleSetLabelsAreStableAndUnique(t *testing.T) {
	runnerSet := &v1alpha1.AutoscalingRunnerSet{
		ObjectMeta: metav1.ObjectMeta{Name: "runner-set"},
		Spec: v1alpha1.AutoscalingRunnerSetSpec{
			RunnerScaleSetLabels: []string{"z-label", "runner-set", "a-label", "z-label"},
		},
	}

	want := []scaleset.Label{
		{Name: "runner-set", Type: "System"},
		{Name: "a-label", Type: "System"},
		{Name: "z-label", Type: "System"},
	}
	got := runnerScaleSetLabels(runnerSet)
	if len(got) != len(want) {
		t.Fatalf("got %d labels, want %d: %#v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("label %d = %#v, want %#v", i, got[i], want[i])
		}
	}

	firstHash := runnerScaleSetLabelsHash(runnerSet)
	runnerSet.Spec.RunnerScaleSetLabels = []string{"a-label", "z-label"}
	if gotHash := runnerScaleSetLabelsHash(runnerSet); gotHash != firstHash {
		t.Fatalf("equivalent labels produced different hashes: %q and %q", firstHash, gotHash)
	}
}
