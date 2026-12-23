package controller

import (
	"encoding/json"
	"strconv"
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
	requestHeadersReceivedTimeout := gwapiv1.Duration("30s")
	streamIdleTimeout := gwapiv1.Duration("2m")
	tcpIdleTimeout := gwapiv1.Duration("5m")
	policy.Spec.Timeout = &egv1a1.ClientTimeout{
		HTTP: &egv1a1.HTTPClientTimeout{
			RequestHeadersReceivedTimeout: &requestHeadersReceivedTimeout,
			StreamIdleTimeout:             &streamIdleTimeout,
		},
		TCP: &egv1a1.TCPClientTimeout{IdleTimeout: &tcpIdleTimeout},
	}
	if err := r.Update(ctx, policy); err != nil {
		t.Fatal(err)
	}
	const wantWithCustomHeaders = `{"requestID":"PreserveOrGenerate","earlyRequestHeaders":{"set":[{"name":"X-Custom","value":"custom"}],"remove":["X-Other-Request","X-Forwarded-For"]},"lateResponseHeaders":{"remove":["X-Other"]}}`
	policy = reconcile(wantWithCustomHeaders)

	policy.Spec.Headers.EarlyRequestHeaders.Remove = []string{"X-Other-Request", "x-forwarded-for"}
	if err := r.Update(ctx, policy); err != nil {
		t.Fatal(err)
	}
	wantWithLowercase := strings.Replace(wantWithCustomHeaders, "X-Forwarded-For", "x-forwarded-for", 1)
	policy = reconcile(wantWithLowercase)
	if policy.Spec.Timeout.HTTP.IdleTimeout == nil ||
		*policy.Spec.Timeout.HTTP.IdleTimeout != clientIdleTimeout {
		t.Errorf("HTTP idle timeout = %v, want %q", policy.Spec.Timeout.HTTP.IdleTimeout, clientIdleTimeout)
	}
	if policy.Spec.Timeout.HTTP.RequestHeadersReceivedTimeout == nil ||
		*policy.Spec.Timeout.HTTP.RequestHeadersReceivedTimeout != requestHeadersReceivedTimeout {
		t.Errorf("request headers received timeout = %v, want %q",
			policy.Spec.Timeout.HTTP.RequestHeadersReceivedTimeout, requestHeadersReceivedTimeout)
	}
	if policy.Spec.Timeout.HTTP.StreamIdleTimeout == nil ||
		*policy.Spec.Timeout.HTTP.StreamIdleTimeout != streamIdleTimeout {
		t.Errorf("HTTP stream idle timeout = %v, want %q",
			policy.Spec.Timeout.HTTP.StreamIdleTimeout, streamIdleTimeout)
	}
	if policy.Spec.Timeout.TCP == nil || policy.Spec.Timeout.TCP.IdleTimeout == nil ||
		*policy.Spec.Timeout.TCP.IdleTimeout != tcpIdleTimeout {
		t.Errorf("TCP idle timeout = %v, want %q", policy.Spec.Timeout.TCP, tcpIdleTimeout)
	}
	if got := reconcile(wantWithLowercase); got.ResourceVersion != policy.ResourceVersion {
		t.Fatal("an up-to-date policy should not be updated")
	}

	fullRemovalList := make([]string, maxHTTPHeaderFilterEntries)
	for i := range fullRemovalList {
		fullRemovalList[i] = "X-Other-" + strconv.Itoa(i)
	}
	policy.Spec.Headers.EarlyRequestHeaders.Remove = fullRemovalList
	policy.Spec.Headers.EarlyRequestHeaders.RemoveOnMatch = nil
	oldIdleTimeout := gwapiv1.Duration("5m")
	policy.Spec.Timeout.HTTP.IdleTimeout = &oldIdleTimeout
	if err := r.Update(ctx, policy); err != nil {
		t.Fatal(err)
	}
	if err := r.ensureClientTrafficPolicy(ctx, gateway); err != nil {
		t.Fatal(err)
	}
	if err := r.Get(ctx, key, policy); err != nil {
		t.Fatal(err)
	}
	earlyHeaders := policy.Spec.Headers.EarlyRequestHeaders
	if len(earlyHeaders.Remove) != maxHTTPHeaderFilterEntries {
		t.Fatalf("remove list has %d entries, want %d", len(earlyHeaders.Remove), maxHTTPHeaderFilterEntries)
	}
	for i, header := range fullRemovalList {
		if earlyHeaders.Remove[i] != header {
			t.Errorf("remove[%d] = %q, want %q", i, earlyHeaders.Remove[i], header)
		}
	}
	if len(earlyHeaders.RemoveOnMatch) != 1 ||
		earlyHeaders.RemoveOnMatch[0].Value != forwardedForHeader {
		t.Errorf("removeOnMatch = %+v, want one exact matcher for %q",
			earlyHeaders.RemoveOnMatch, forwardedForHeader)
	}
	if policy.Spec.Timeout.HTTP.IdleTimeout == nil ||
		*policy.Spec.Timeout.HTTP.IdleTimeout != clientIdleTimeout {
		t.Errorf("HTTP idle timeout = %v, want %q",
			policy.Spec.Timeout.HTTP.IdleTimeout, clientIdleTimeout)
	}
	if policy.Spec.Timeout.HTTP.RequestHeadersReceivedTimeout == nil ||
		*policy.Spec.Timeout.HTTP.RequestHeadersReceivedTimeout != requestHeadersReceivedTimeout {
		t.Errorf("request headers received timeout = %v, want %q",
			policy.Spec.Timeout.HTTP.RequestHeadersReceivedTimeout, requestHeadersReceivedTimeout)
	}
}
