package store_test

import (
	"context"
	"testing"
)

func TestSetAdminGrantsAndRevokes(t *testing.T) {
	st, userID := storeWithUser(t)
	ctx := context.Background()

	check := func(want bool) {
		t.Helper()
		got, err := st.IsAdmin(ctx, userID)
		if err != nil || got != want {
			t.Fatalf("IsAdmin: got %v, err %v; want %v", got, err, want)
		}
	}

	check(false)
	for _, admin := range []bool{true, false} {
		if err := st.SetAdmin(ctx, "ana", admin); err != nil {
			t.Fatal(err)
		}
		check(admin)
	}
}
