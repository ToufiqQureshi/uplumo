package adksession

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"google.golang.org/adk/v2/tool/toolauth"
)

const (
	appPrefix  = "app:"
	userPrefix = "user:"
	tempPrefix = "temp:"
)

// extractStateDeltas splits a single state delta map into three separate maps
// for app, user, and session states based on key prefixes.
// Temporary keys (starting with tempPrefix) are ignored.
func extractStateDeltas(delta map[string]any) (
	appStateDelta, userStateDelta, sessionStateDelta map[string]any,
) {
	// Initialize the maps to be returned.
	appStateDelta = make(map[string]any)
	userStateDelta = make(map[string]any)
	sessionStateDelta = make(map[string]any)

	if delta == nil {
		return appStateDelta, userStateDelta, sessionStateDelta
	}

	for key, value := range delta {
		if cleanKey, found := strings.CutPrefix(key, appPrefix); found {
			appStateDelta[cleanKey] = value
		} else if cleanKey, found := strings.CutPrefix(key, userPrefix); found {
			userStateDelta[cleanKey] = value
		} else if !strings.HasPrefix(key, tempPrefix) {
			// This key belongs to the session state, as long as it's not temporary.
			sessionStateDelta[key] = value
		}
	}
	return appStateDelta, userStateDelta, sessionStateDelta
}

// mergeStates combines app, user, and session state maps into a single map
// for client-side responses, adding the appropriate prefixes back.
func mergeStates(appState, userState, sessionState map[string]any) map[string]any {
	// Pre-allocate map capacity for efficiency.
	totalSize := len(appState) + len(userState) + len(sessionState)
	mergedState := make(map[string]any, totalSize)

	maps.Copy(mergedState, sessionState)

	for key, value := range appState {
		mergedState[appPrefix+key] = value
	}

	for key, value := range userState {
		mergedState[userPrefix+key] = value
	}

	return mergedState
}

// checkRequestedAuthConfigs returns an error when a request in configs would
// not read back from storage as a [toolauth.Config]. A struct literal is not
// checked when it is built, as adk-python checks an AuthConfig, and
// [toolauth.Config.MarshalJSON] accepts configs that
// [toolauth.Config.UnmarshalJSON] refuses. We call this before we append an
// event, so we don't store a request we could not load again.
//
// The configs are read back with every number as a float64, as databases
// store them in that form, so an int64 such as an ExpiresAt that the
// conversion rounds out of range is refused too.
func checkRequestedAuthConfigs(configs map[string]toolauth.Config) error {
	if len(configs) == 0 {
		return nil
	}
	b, err := json.Marshal(configs)
	if err != nil {
		return fmt.Errorf("encode requested auth configs: %w", err)
	}
	var stored any
	if err := json.Unmarshal(b, &stored); err != nil {
		return fmt.Errorf("decode requested auth configs: %w", err)
	}
	if b, err = json.Marshal(stored); err != nil {
		return fmt.Errorf("encode requested auth configs: %w", err)
	}
	var decoded map[string]toolauth.Config
	if err := json.Unmarshal(b, &decoded); err != nil {
		return fmt.Errorf("requested auth configs do not decode: %w", err)
	}
	return nil
}
