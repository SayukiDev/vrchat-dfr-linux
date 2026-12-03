// Native test: c++ -std=c++17 -O2 -Isrc/dxvk tests/gaze_config_unit.cpp -o /tmp/gaze-config-unit
#include "dxvk_gaze_config.h"
#include <cassert>
#include <iostream>

using namespace dxvk;

int main()
{
  {
    // Defaults match the values used when no variable is set.
    GazeSettings s;
    assert(s.r1 == 0.20f && s.r2 == 0.40f && s.fullArea == -1.0f && s.midArea == -1.0f);
    assert(s.coarse == 5u && !s.autoCoarse && s.frame == 0u && !s.dot && s.dotRadius == 24);
    assert(!s.flipY && !s.swapEyes && s.gainY == 1.0f);
    assert(s.forceFlipX[0] == -1 && s.forceFlipX[1] == -1 && s.forceFlipY[0] == -1 && s.forceFlipY[1] == -1);
  }
  {
    // Every listed name is accepted; unrelated and non-live names are not.
    GazeSettings s;
    for (const char *name : GazeSettingNames)
      assert(applyGazeSetting(s, name, ""));
    assert(!applyGazeSetting(s, "DXVK_GAZE_FMT", "97"));
    assert(!applyGazeSetting(s, "DXVK_GAZE_VRS", "1"));
    assert(!applyGazeSetting(s, "FULL_AREA", "45"));
    assert(!applyGazeSetting(s, "", "1"));
    // Empty values behave like unset variables.
    assert(s.coarse == 5u && s.forceFlipX[0] == -1 && s.gainY == 1.0f);
  }
  {
    // The shipped launch-option format, with comments, export and blanks.
    GazeSettings s;
    parseGazeSettings(s,
        "# comment\r\n"
        "DXVK_GAZE_VRS=1\n"
        "DXVK_GAZE_FMT=97\n"
        "DXVK_GAZE_FLIP_Y=1\n"
        "  export DXVK_GAZE_FULL_AREA = 45 \n"
        "DXVK_GAZE_MID_AREA=65\r\n"
        "DXVK_GAZE_COARSE=auto\n"
        "# DXVK_GAZE_DOT=1\n"
        "not a setting\n"
        "DXVK_GAZE_FRAME=1\n"
        "DXVK_GAZE_FLIPX_R=0\n"
        "DXVK_GAZE_GAIN_Y=1.5");
    assert(s.flipY && s.fullArea == 45.0f && s.midArea == 65.0f && s.autoCoarse);
    assert(!s.dot && s.frame == 3u && s.gainY == 1.5f);
    assert(s.forceFlipX[0] == -1 && s.forceFlipX[1] == 0);
    // Later lines win, and a number leaves automatic rate selection.
    parseGazeSettings(s, "DXVK_GAZE_COARSE=10\nDXVK_GAZE_FRAME=8\nDXVK_GAZE_FRAME=0\nDXVK_GAZE_DOT=1\nDXVK_GAZE_DOT_RADIUS=40\n");
    assert(!s.autoCoarse && s.coarse == 10u && s.frame == 0u && s.dot && s.dotRadius == 40);
    parseGazeSettings(s, "DXVK_GAZE_FRAME=5\nDXVK_GAZE_MAXRATE=6\nDXVK_GAZE_SWAP_EYES=1\nDXVK_GAZE_FLIPY_L=1");
    assert(s.frame == 5u && s.coarse == 6u && s.swapEyes && s.forceFlipY[0] == 1);
    parseGazeSettings(s, "DXVK_GAZE_FRAME=1000\nDXVK_GAZE_R1=0.06\nDXVK_GAZE_R2=0.12\nDXVK_GAZE_FLIP_Y=0");
    assert(s.frame == 64u && s.r1 == 0.06f && s.r2 == 0.12f && !s.flipY);
    assert(!s.idle && s.idleDelay == 2.0f);
    parseGazeSettings(s, "DXVK_GAZE_IDLE=1\nDXVK_GAZE_IDLE_DELAY=0.5");
    assert(s.idle && s.idleDelay == 0.5f);
    parseGazeSettings(s, "DXVK_GAZE_IDLE=0\nDXVK_GAZE_IDLE_DELAY=-3");
    assert(!s.idle && s.idleDelay == 0.0f);
    // Empty input and lines without a value change nothing.
    const GazeSettings before = s;
    parseGazeSettings(s, "");
    parseGazeSettings(s, "\n\n=\nDXVK_GAZE_FULL_AREA=\nDXVK_GAZE_FULL_AREA\n");
    assert(s.fullArea == before.fullArea && s.frame == before.frame);
  }
  std::cout << "Gaze live config tests passed\n";
}
