package controller

import (
	"encoding/json"
	"strings"
	"testing"

	egv1a1 "github.com/envoyproxy/gateway/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	gwapiv1 "sigs.k8s.io/gateway-api/apis/v1"
)

func TestEnsureClientTrafficPolicyReconcilesHeaders(t *testing.T) {
	t.Setenv(enableClientTrafficPolicyPQCEnvVar, "true")
	scheme := runtime.NewScheme()
	if err := gwapiv1.Install(scheme); err != nil {
		t.Fatal(err)
	}
	if err := egv1a1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	gateway := &gwapiv1.Gateway{
		ObjectMeta: metav1.ObjectMeta{Name: "gw", Namespace: "team", UID: "gateway-uid"},
	}
	r := &HTTPRouteReconciler{
		Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(gateway).Build(),
		Scheme: scheme,
	}
	key := client.ObjectKey{Name: gateway.Name + clientTrafficPolicyNameSuffix, Namespace: gateway.Namespace}
	ctx := t.Context()
	reconcile := func(want string) *egv1a1.ClientTrafficPolicy {
		t.Helper()
		if err := r.ensureClientTrafficPolicy(ctx, gateway); err != nil {
			t.Fatal(err)
		}
		policy := &egv1a1.ClientTrafficPolicy{}
		if err := r.Get(ctx, key, policy); err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(policy.Spec.Headers)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Fatalf("headers = %s, want %s", got, want)
		}
		return policy
	}

	const want = `{"earlyRequestHeaders":{"remove":["X-Forwarded-For"]}}`
	policy := reconcile(want)

	policy.Spec.Headers = nil
	if err := r.Update(ctx, policy); err != nil {
		t.Fatal(err)
	}
	policy = reconcile(want)

	preserveOrGenerate := egv1a1.RequestIDActionPreserveOrGenerate
	policy.Spec.Headers.RequestID = &preserveOrGenerate
	policy.Spec.Headers.EarlyRequestHeaders = &egv1a1.HTTPHeaderFilter{
		Set:    []gwapiv1.HTTPHeader{{Name: "X-Custom", Value: "custom"}},
		Remove: []string{"X-Other-Request"},
	}
	policy.Spec.Headers.LateResponseHeaders = &egv1a1.HTTPHeaderFilter{Remove: []string{"X-Other"}}
	if err := r.Update(ctx, policy); err != nil {
		t.Fatal(err)
	}
	const wantWithCustomHeaders = `{"requestID":"PreserveOrGenerate","earlyRequestHeaders":{"set":[{"name":"X-Custom","value":"custom"}],"remove":["X-Other-Request","X-Forwarded-For"]},"lateResponseHeaders":{"remove":["X-Other"]}}`
	policy = reconcile(wantWithCustomHeaders)

	policy.Spec.Headers.EarlyRequestHeaders.Remove = []string{"X-Other-Request", "x-forwarded-for"}
	policy.Spec.Timeout = nil
	if err := r.Update(ctx, policy); err != nil {
		t.Fatal(err)
	}
	wantWithLowercase := strings.Replace(wantWithCustomHeaders, "X-Forwarded-For", "x-forwarded-for", 1)
	policy = reconcile(wantWithLowercase)
	if got := reconcile(wantWithLowercase); got.ResourceVersion != policy.ResourceVersion {
		t.Fatal("an up-to-date policy should not be updated")
	}
}
