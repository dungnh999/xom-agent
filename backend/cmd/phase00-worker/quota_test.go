package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPinnedAppServerQuotaExchange(t *testing.T) {
	const data = `{"id":1,"result":{"userAgent":"codex/0.180.0"}}
{"method":"account/rateLimits/updated","params":{"rateLimits":{"limitId":"another","primary":{"usedPercent":10,"windowDurationMins":30,"resetsAt":null}}}}
{"id":2,"result":{"accountId":"private-account-id","ordinaryUsageAllowed":true,"rateLimits":{"limitId":"codex","primary":{"usedPercent":88,"windowDurationMins":20,"resetsAt":2000000000}},"rateLimitsByLimitId":{"codex":{"limitId":"codex","planType":"business","primary":{"usedPercent":22,"windowDurationMins":60,"resetsAt":2000000000},"secondary":{"usedPercent":3,"windowDurationMins":10080,"resetsAt":2000001000}}}}}
`
	var requests bytes.Buffer
	snapshot, err := quotaExchange(strings.NewReader(data), &requests, 123)
	if err != nil || snapshot == nil || snapshot.UsageAllowed == nil || !*snapshot.UsageAllowed || len(snapshot.Windows) != 3 {
		t.Fatalf("unexpected snapshot: %+v, %v", snapshot, err)
	}
	if snapshot.ReadAtMillis != 123 || snapshot.Windows[0].Bucket != "another" || snapshot.Windows[0].PlanType != "" ||
		snapshot.Windows[1].PlanType != "business" ||
		snapshot.Windows[1].RemainingPercent != 78 || *snapshot.Windows[1].WindowDurationMins != 60 ||
		*snapshot.Windows[2].WindowDurationMins != 10080 {
		t.Fatalf("wrong windows: %+v", snapshot.Windows)
	}
	for _, method := range []string{`"initialize"`, `"initialized"`, `"account/rateLimits/read"`} {
		if !strings.Contains(requests.String(), method) {
			t.Fatalf("missing %s in handshake", method)
		}
	}
	if strings.Count(requests.String(), "\n") != 3 {
		t.Fatal("unexpected RPC sent")
	}
}

func TestQuotaDoesNotInferPermissionFromNotificationOrPercent(t *testing.T) {
	const data = `{"id":1,"result":{}}
{"method":"account/rateLimits/updated","params":{"ordinaryUsageAllowed":true,"rateLimits":{"limitId":"codex","primary":{"usedPercent":0}}}}
{"id":2,"result":{"rateLimits":{"limitId":"codex","primary":{"usedPercent":0,"windowDurationMins":null,"resetsAt":null}}}}
`
	snapshot, err := quotaExchange(strings.NewReader(data), &bytes.Buffer{}, 123)
	if err != nil || snapshot == nil || snapshot.UsageAllowed != nil || len(snapshot.Windows) != 1 {
		t.Fatalf("notification or percent incorrectly authorized resume: %+v, %v", snapshot, err)
	}
	const failed = `{"id":1,"result":{}}
{"id":2,"error":{"code":-32600,"message":"authentication required"}}
`
	if quota, err := quotaExchange(strings.NewReader(failed), &bytes.Buffer{}, 123); err == nil || quota != nil {
		t.Fatal("failed reads must return Unknown")
	}
}
