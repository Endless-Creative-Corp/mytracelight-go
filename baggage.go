package mytracelight

import (
	"fmt"
	"strings"

	"github.com/Endless-Creative-Corp/mytracelight-go/internal/debuglog"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/otel/baggage"
)

// MergeBaggage merges an existing baggage header with a MyTraceLight-generated one.
//
// Existing third-party members are preserved. If both baggage strings contain
// the same member key, the MyTraceLight-generated member wins. The helper is best-effort
// and only keeps the mytracelight baggage in case the existing one is malformed.
func MergeBaggage(existingHeader, mytracelightHeader string) (string, error) {
	// TODO: we are reparsing the headers here, because we currently don't
	// expose a method to get only DSC or its baggage members.
	mytracelightBaggage, err := baggage.Parse(mytracelightHeader)
	if err != nil {
		return "", fmt.Errorf("cannot parse mytracelightHeader: %w", err)
	}

	existingBaggage, err := baggage.Parse(existingHeader)
	if err != nil {
		if mytracelightBaggage.Len() == 0 {
			return "", fmt.Errorf("cannot parse existingHeader: %w", err)
		}
		// in case that the incoming header is malformed we should only
		// care about merging mytracelight related baggage information for distributed tracing.
		debuglog.Printf("malformed incoming header: %v", err)
		return mytracelightBaggage.String(), nil
	}

	mytracelightKeys := make(map[string]struct{}, mytracelightBaggage.Len())
	for _, member := range mytracelightBaggage.Members() {
		mytracelightKeys[member.Key()] = struct{}{}
	}

	parts := make([]string, 0, mytracelightBaggage.Len()+existingBaggage.Len())
	if s := mytracelightBaggage.String(); s != "" {
		parts = append(parts, s)
	}
	for _, member := range existingBaggage.Members() {
		if _, collides := mytracelightKeys[member.Key()]; collides {
			continue
		}
		parts = append(parts, member.String())
	}

	return strings.Join(parts, ","), nil
}
