package models

import "testing"

func TestReservationStatusIsValid(t *testing.T) {
	t.Parallel()

	valid := []ReservationStatus{
		ReservationStatusActive,
		ReservationStatusConfirmed,
		ReservationStatusExpired,
		ReservationStatusCancelled,
	}
	for _, st := range valid {
		if !st.IsValid() {
			t.Fatalf("expected status %q to be valid", st)
		}
	}

	invalid := []ReservationStatus{
		"",
		"PENDING",
		"active",
		"DELETED",
	}
	for _, st := range invalid {
		if st.IsValid() {
			t.Fatalf("expected status %q to be invalid", st)
		}
	}
}
