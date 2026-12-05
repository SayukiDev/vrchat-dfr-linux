package openvr

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	vr "github.com/SayukiDev/openvr-go/openvr"
)

// The one action of the app in SteamVR's input system: the headset's eye
// tracker. How far the eyes are open is only told through an action.
const (
	actionSet    = "/actions/main"
	actionEyes   = actionSet + "/in/eyes"
	manifestName = "actions.json"
	// eyeSource is where a headset's driver puts its eye tracker: the
	// component "/eyetracking" of the headset.
	eyeSource = "/user/head/eyetracking"
)

// EyeSample is what the headset's eye tracker says of the eyes at a moment.
type EyeSample struct {
	// Active says the headset has an eye tracker that SteamVR's input
	// reads: the rest means nothing without it.
	Active bool
	// OpenValid says Open holds how far the eyelids are open: left, then
	// right, 0 shut and 1 wide open. Not every driver tells.
	OpenValid bool
	Open      [2]float32
}

// input is the session's side of SteamVR's input system.
type input struct {
	in   *vr.IVRInput
	sets []vr.VRActiveActionSet
	eyes vr.VRActionHandle
}

// writeManifest writes the action manifest into dir, with the binding of
// the eye tracker for the headset of controller type hmd, and returns the
// manifest's path.
func writeManifest(dir, hmd string) (string, error) {
	type obj = map[string]any
	files := map[string]obj{
		manifestName: {
			"actions":      []obj{{"name": actionEyes, "type": "eyetracking", "requirement": "optional"}},
			"action_sets":  []obj{{"name": actionSet, "usage": "leftright"}},
			"localization": []obj{{"language_tag": "ja_JP", actionSet: "DFR Manager", actionEyes: "視線"}},
		},
	}
	if hmd != "" {
		binding := "bindings_" + hmd + ".json"
		files[binding] = obj{
			"controller_type": hmd,
			"name":            "DFR Manager",
			"description":     "",
			"bindings": obj{actionSet: obj{
				"eyetracking": []obj{{"output": actionEyes, "path": eyeSource}},
			}},
		}
		files[manifestName]["default_bindings"] = []obj{{"controller_type": hmd, "binding_url": binding}}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	for name, content := range files {
		data, err := json.MarshalIndent(content, "", "  ")
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, manifestName), nil
}

// InitInput gives SteamVR the app's action and its binding, kept in dir.
// Until it has, Eyes sees nothing.
func (s *Session) InitInput(dir string) error {
	in := vr.VRInput()
	if in == nil {
		return errors.New("openvr: SteamVR has no " + vr.IVRInputVersion)
	}
	manifest, err := writeManifest(dir, s.stringProp(HMD, vr.PropControllerTypeString))
	if err != nil {
		return err
	}
	if err := in.SetActionManifestPath(manifest).Err(); err != nil {
		return fmt.Errorf("openvr: SetActionManifestPath: %w", err)
	}
	i := &input{in: in}
	var set vr.VRActionSetHandle
	if err := in.GetActionSetHandle(actionSet, &set).Err(); err != nil {
		return fmt.Errorf("openvr: %s: %w", actionSet, err)
	}
	if err := in.GetActionHandle(actionEyes, &i.eyes).Err(); err != nil {
		return fmt.Errorf("openvr: %s: %w", actionEyes, err)
	}
	// At the priority of any application: the set has no button to take
	// from the game.
	i.sets = []vr.VRActiveActionSet{{ActionSet: set}}
	s.input = i
	return nil
}

// UpdateInput reads the action anew, before Eyes is asked.
func (s *Session) UpdateInput() {
	if s.input != nil {
		s.input.in.UpdateActionState(s.input.sets)
	}
}

// Eyes reads the headset's eye tracker. The sample is not Active before
// InitInput, or for a headset SteamVR's input has no eye tracker of.
func (s *Session) Eyes() EyeSample {
	i := s.input
	if i == nil {
		return EyeSample{}
	}
	var data vr.VREyeTrackingData
	if i.in.GetEyeTrackingDataRelativeToNow(i.eyes, vr.TrackingUniverseStanding, 0, &data) != vr.VRInputErrorNone {
		return EyeSample{}
	}
	return EyeSample{Active: data.Active, OpenValid: data.EyeOpennessValid, Open: data.EyeOpenness}
}
