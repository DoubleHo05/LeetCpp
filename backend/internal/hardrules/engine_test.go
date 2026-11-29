package hardrules

import (
	"testing"
)

func TestExtractBannedNames(t *testing.T) {
	tests := []struct {
		constraint string
		wantBanned []string
		wantDecide bool
	}{
		{
			constraint: "Do not use `std::sort`",
			wantBanned: []string{"std::sort"},
			wantDecide: true,
		},
		{
			constraint: "Do not call `std::sort` or `qsort` in your code",
			wantBanned: []string{"std::sort", "qsort"},
			wantDecide: true,
		},
		{
			constraint: "Do not use `std::stable_sort`",
			wantBanned: []string{"std::stable_sort"},
			wantDecide: true,
		},
		{
			constraint: "Implement the sorting algorithm recursively with merge step",
			wantBanned: nil,
			wantDecide: false,
		},
	}

	for _, tt := range tests {
		banned, ok := ExtractBannedNames(tt.constraint)
		if ok != tt.wantDecide {
			t.Errorf("ExtractBannedNames(%q) ok = %v, want %v", tt.constraint, ok, tt.wantDecide)
		}
		if len(banned) != len(tt.wantBanned) {
			t.Errorf("ExtractBannedNames(%q) got %v, want %v", tt.constraint, banned, tt.wantBanned)
		}
	}
}

func TestHardRulesTraps_MustNotFire(t *testing.T) {
	engine := NewEngine()
	constraint := "Do not use `std::sort`"

	// Trap 1: Custom namespace sort
	code1 := `
#include <iostream>

namespace MyLib {
    void sort(int* a, int n) {
        // Simple manual bubble sort
        for (int i = 0; i < n; i++) {
            for (int j = 0; j < n - 1; j++) {
                if (a[j] > a[j+1]) {
                    int tmp = a[j];
                    a[j] = a[j+1];
                    a[j+1] = tmp;
                }
            }
        }
    }
}

int main() {
    int arr[] = {3, 1, 2};
    MyLib::sort(arr, 3);
    return 0;
}
`
	res1, decided1 := engine.EvaluateConstraint(code1, constraint)
	if !decided1 {
		t.Fatal("expected hard rule to decide ban-list constraint")
	}
	if res1.Verdict != "pass" {
		t.Fatalf("Trap 1 fired wrongly: expected 'pass', got %q with evidence: %+v", res1.Verdict, res1.Evidence)
	}

	// Trap 2: Banned function inside comments
	code2 := `
#include <iostream>

// Note: Do not use std::sort here, because teacher disallowed std::sort!
/* We could have called std::sort(a, a+n); but we wrote mergeSort instead */
void mergeSort(int* a, int n) {}

int main() {
    return 0;
}
`
	res2, decided2 := engine.EvaluateConstraint(code2, constraint)
	if !decided2 || res2.Verdict != "pass" {
		t.Fatalf("Trap 2 (comment) fired wrongly: got verdict %q, evidence: %+v", res2.Verdict, res2.Evidence)
	}

	// Trap 3: Banned function inside string literals
	code3 := `
#include <iostream>

int main() {
    std::cout << "Calling std::sort is forbidden in this lab!" << std::endl;
    std::string warning = "std::sort(arr, arr + n)";
    return 0;
}
`
	res3, decided3 := engine.EvaluateConstraint(code3, constraint)
	if !decided3 || res3.Verdict != "pass" {
		t.Fatalf("Trap 3 (string literal) fired wrongly: got verdict %q, evidence: %+v", res3.Verdict, res3.Evidence)
	}

	// Trap 4: <algorithm> included only for std::swap
	code4 := `
#include <iostream>
#include <algorithm>

void mySort(int* a, int n) {
    for (int i = 0; i < n; i++) {
        for (int j = i + 1; j < n; j++) {
            if (a[i] > a[j]) {
                std::swap(a[i], a[j]);
            }
        }
    }
}

int main() {
    return 0;
}
`
	res4, decided4 := engine.EvaluateConstraint(code4, constraint)
	if !decided4 || res4.Verdict != "pass" {
		t.Fatalf("Trap 4 (algorithm for swap) fired wrongly: got verdict %q, evidence: %+v", res4.Verdict, res4.Evidence)
	}

	// Trap 5: Member function call object.sort()
	code5 := `
#include <iostream>
#include <list>

int main() {
    std::list<int> myList = {3, 1, 2};
    myList.sort(); // list member sort, not std::sort algorithm
    return 0;
}
`
	res5, decided5 := engine.EvaluateConstraint(code5, constraint)
	if !decided5 || res5.Verdict != "pass" {
		t.Fatalf("Trap 5 (member sort) fired wrongly: got verdict %q, evidence: %+v", res5.Verdict, res5.Evidence)
	}
}

func TestHardRulesViolations_MustCatch(t *testing.T) {
	engine := NewEngine()
	constraint := "Do not use `std::sort`"

	// Direct call to std::sort
	code := `#include <iostream>
#include <algorithm>

int main() {
    int a[] = {5, 2, 4, 1};
    std::sort(a, a + 4);
    return 0;
}`

	res, decided := engine.EvaluateConstraint(code, constraint)
	if !decided {
		t.Fatal("expected hard rule to decide ban-list constraint")
	}
	if res.Verdict != "violation" {
		t.Fatalf("expected 'violation', got %q", res.Verdict)
	}
	if len(res.Evidence) != 1 {
		t.Fatalf("expected 1 evidence line, got %d", len(res.Evidence))
	}
	if res.Evidence[0].Line != 6 {
		t.Errorf("expected evidence line 6, got %d", res.Evidence[0].Line)
	}
	if res.Evidence[0].Text != "    std::sort(a, a + 4);" {
		t.Errorf("evidence text mismatch: %q", res.Evidence[0].Text)
	}
}

func TestQualifiedCallsAndImports(t *testing.T) {
	engine := NewEngine()
	for _, tc := range []struct {
		name, source, want string
	}{
		{"formatting", "std ::\n sort\n (a, b);", "violation"},
		{"using declaration", "using std::sort;\nsort(a, b);", "violation"},
		{"different namespace", "other::std::sort(a, b);", "pass"},
		{"own function with using directive", "using namespace std; namespace app { void sort(int n) {} void f() { sort(5); } } app::sort(5);", "pass"},
		{"multiple calls", "other::std::sort(a, b); std::sort(a, b);", "violation"},
		{"custom raw string", `auto msg = R"delim(" std::sort(a, b);)delim";`, "pass"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, decided := engine.EvaluateConstraint(tc.source, "Do not use `std::sort`")
			if !decided || result.Verdict != tc.want {
				t.Fatalf("got %v, %t, want %s", result, decided, tc.want)
			}
		})
	}
}
