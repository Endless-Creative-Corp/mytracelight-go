package mytracelight

import "testing"

func TestMergeBaggage(t *testing.T) {
	t.Run("both empty", func(t *testing.T) {
		got, err := MergeBaggage("", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "" {
			t.Fatalf("expected empty baggage, got %q", got)
		}
	})

	t.Run("empty existing returns mytracelight baggage", func(t *testing.T) {
		got, err := MergeBaggage("", "mytracelight-trace_id=123,mytracelight-sampled=true")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		assertBaggageStringsEqual(t, got, "mytracelight-trace_id=123,mytracelight-sampled=true")
	})

	t.Run("empty mytracelight returns existing baggage", func(t *testing.T) {
		got, err := MergeBaggage("othervendor=bla", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		assertBaggageStringsEqual(t, got, "othervendor=bla")
	})

	t.Run("preserves third party members", func(t *testing.T) {
		got, err := MergeBaggage("othervendor=bla", "mytracelight-trace_id=123,mytracelight-sampled=true")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		assertBaggageStringsEqual(t, got, "othervendor=bla,mytracelight-trace_id=123,mytracelight-sampled=true")
	})

	t.Run("mytracelight members override existing members", func(t *testing.T) {
		got, err := MergeBaggage(
			"othervendor=bla,mytracelight-trace_id=old,mytracelight-sampled=false",
			"mytracelight-trace_id=new,mytracelight-sampled=true",
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		assertBaggageStringsEqual(t, got, "othervendor=bla,mytracelight-trace_id=new,mytracelight-sampled=true")
	})

	t.Run("invalid existing returns mytracelight baggage", func(t *testing.T) {
		got, err := MergeBaggage("not-valid", "mytracelight-trace_id=123,mytracelight-sampled=true")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		assertBaggageStringsEqual(t, got, "mytracelight-trace_id=123,mytracelight-sampled=true")
	})

	t.Run("invalid mytracelight returns empty and error", func(t *testing.T) {
		got, err := MergeBaggage("othervendor=bla", "mytracelight-trace_id=123,invalid member,mytracelight-sampled=true")
		if err == nil {
			t.Fatal("expected error")
		}
		if got != "" {
			t.Fatalf("expected empty baggage, got %q", got)
		}
	})

	t.Run("invalid existing with empty mytracelight still errors", func(t *testing.T) {
		got, err := MergeBaggage("not-valid", "")
		if err == nil {
			t.Fatal("expected error")
		}
		if got != "" {
			t.Fatalf("expected empty baggage, got %q", got)
		}
	})
}
