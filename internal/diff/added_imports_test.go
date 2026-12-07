// Copyright 2026 Rohit Mishra
// SPDX-License-Identifier: Apache-2.0

package diff

import (
	"reflect"
	"testing"
)

func TestParseUnifiedDiffAddedImports(t *testing.T) {
	raw := `diff --git a/internal/store/planted.go b/internal/store/planted.go
new file mode 100644
--- /dev/null
+++ b/internal/store/planted.go
@@ -0,0 +1,3 @@
+package store
+
+import _ "github.com/acme/app/internal/api"
diff --git a/internal/store/db.go b/internal/store/db.go
--- a/internal/store/db.go
+++ b/internal/store/db.go
@@ -3,0 +4,2 @@ import (
+	"strings"
+	authz "github.com/acme/app/internal/auth"
@@ -40,0 +43 @@ func names() []string {
+	return []string{"github.com/not/an/import",}
diff --git a/server/polar/kit/math.py b/server/polar/kit/math.py
--- a/server/polar/kit/math.py
+++ b/server/polar/kit/math.py
@@ -10,0 +11,2 @@ def f():
+    from polar.models import Order
+    import polar.checkout.service
diff --git a/src/models/A.ts b/src/models/A.ts
--- a/src/models/A.ts
+++ b/src/models/A.ts
@@ -1,0 +2 @@
+import { apiV1Router } from '../routers/apiV1Router';
`
	deltas := ParseUnifiedDiff(raw)
	got := map[string][]string{}
	for _, d := range deltas {
		got[d.FilePath] = d.AddedImports
	}
	want := map[string][]string{
		"internal/store/planted.go": {"github.com/acme/app/internal/api"},
		"internal/store/db.go":      {"strings", "github.com/acme/app/internal/auth"},
		"server/polar/kit/math.py":  {"polar.models", "polar.checkout.service"},
		"src/models/A.ts":           {"../routers/apiV1Router"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("added imports:\n got  %v\n want %v", got, want)
	}
}
