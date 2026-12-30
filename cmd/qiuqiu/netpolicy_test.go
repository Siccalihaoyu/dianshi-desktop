package main

import (
	"testing"

	"github.com/arixbit/qiuqiu-desktop/internal/httpx"
)

func TestDirectNetworkPolicyBypassesSystemProxy(t *testing.T) {
	defer httpx.SetBypassProxy(false)
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:7890")
	applyDirectNetworkPolicy()
	if !httpx.BypassProxy() {
		t.Fatal("expected bypass on by default")
	}
	if tr := httpx.NewTransport(); tr.Proxy != nil {
		t.Fatal("bypass transport must not consult a proxy")
	}
}

func TestDirectNetworkPolicyOptOut(t *testing.T) {
	defer httpx.SetBypassProxy(false)
	t.Setenv("DIANSHI_USE_PROXY", "1")
	applyDirectNetworkPolicy()
	if httpx.BypassProxy() {
		t.Fatal("DIANSHI_USE_PROXY=1 must keep the system proxy")
	}
	if tr := httpx.NewTransport(); tr.Proxy == nil {
		t.Fatal("proxy-aware transport expected when opted out")
	}
}
