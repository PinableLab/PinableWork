package repo

import (
	"crypto/sha256"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestProjectRosterVersionPreservesExistingDigest(t *testing.T) {
	for _, members := range [][]domain.ProjectMember{nil, {{UserID: math.MaxInt64, Role: "  VIEWER "}, {UserID: -7, Role: ""}, {UserID: 42, Role: strings.Repeat("X", 100)}, {UserID: 42, Role: "maintainer"}}} {
		original := append([]domain.ProjectMember(nil), members...)
		ordered := append([]domain.ProjectMember(nil), members...)
		sort.Slice(ordered, func(i, j int) bool { return ordered[i].UserID < ordered[j].UserID })
		for _, owner := range []int64{0, math.MinInt64, math.MaxInt64} {
			h := sha256.New()
			fmt.Fprintf(h, "owner:%d\n", owner)
			for _, m := range ordered {
				role, _ := domain.NormalizeProjectMemberRole(m.Role)
				fmt.Fprintf(h, "%d:%s\n", m.UserID, role)
			}
			want := fmt.Sprintf("%x", h.Sum(nil))
			if got := projectMembersVersion(owner, members); got != want {
				t.Fatalf("unordered version %s; want %s", got, want)
			}
			if got := orderedProjectMembersVersion(owner, ordered); got != want {
				t.Fatalf("ordered version %s; want %s", got, want)
			}
		}
		if !reflect.DeepEqual(original, members) {
			t.Fatal("caller roster changed")
		}
	}
}
