#pragma once
#include "deskbrain/settings.h"
#include <optional>
#include <string>
#include <vector>
namespace deskbrain::profiles {
// Profiles / 方案 (batch 8): named bundles of settings + layout ids the
// user switches between (日常 / 工作 / 游戏 / 极简 presets ship built in).
// Switching a profile applies its settings wholesale; the host then
// re-applies Dock/island/widget surfaces from the returned settings and
// loads the named layouts. Scene rules can switch automatically --
// e.g. a fullscreen game selects the 游戏 profile -- but only as a
// suggestion core computes; the host decides whether to honor it and
// always lets a manual switch win until the scene ends.
struct Profile {
    std::string id;   // slug: [a-z0-9-], unique
    std::string name; // display name
    bool builtin = false;
    settings::Settings settings;
    std::string widgetLayoutId = "default";
    std::string fenceLayoutId = "default";
};
bool IsValidProfileId(const std::string& id);
// 日常 / 工作 / 游戏 / 极简, in display order. 游戏 turns the island and
// dynamic wallpaper down and raises the fps cap; 极简 hides running
// area, widgets and organizer; 工作 keeps everything but animations.
std::vector<Profile> BuiltinProfiles();

class ProfileStore {
public:
    ProfileStore(); // starts with the built-in profiles, 日常 active
    const std::vector<Profile>& List() const { return profiles_; }
    const Profile* Find(const std::string& id) const;
    const std::string& ActiveId() const { return activeId_; }
    const Profile* Active() const { return Find(activeId_); }
    // Add a user profile. Fails on invalid/duplicate id or empty name.
    bool Add(Profile profile);
    // Copy an existing profile under a new id/name (never builtin).
    bool Duplicate(const std::string& sourceId, const std::string& newId,
                   const std::string& newName);
    bool Rename(const std::string& id, const std::string& newName);
    // Deletion protection: the active profile and built-in profiles
    // cannot be deleted.
    bool Remove(const std::string& id);
    // Switch active profile; returns the settings to apply. Switching
    // first saves `currentSettings` back into the outgoing profile so
    // tweaks are not lost.
    std::optional<settings::Settings> Switch(
        const std::string& id, const settings::Settings& currentSettings);
    std::string Serialize() const;
    static std::optional<ProfileStore> Parse(const std::string& json);
private:
    std::vector<Profile> profiles_;
    std::string activeId_ = "daily";
};

// Scene-triggered switching rules (placeholder-grade triggers: the host
// reports the context, core picks the profile).
enum class Scene { FullscreenGame, Presentation, BatterySaver, Scheduled };
struct SceneRule {
    Scene scene = Scene::FullscreenGame;
    std::string profileId;
    bool enabled = true;
    int startHour = 9;  // Scheduled only, 0..23
    int endHour = 18;   // Scheduled only, exclusive; wraps midnight
};
struct SceneContext {
    bool fullscreenApp = false;
    bool presenting = false;
    bool onBattery = false;
    int hour = 12; // local hour 0..23
};
// Priority: fullscreen game > presentation > battery > scheduled.
// Returns the profile to switch to, or nullopt to stay. A rule whose
// profile no longer exists is ignored.
std::optional<std::string> EvaluateScene(
    const std::vector<SceneRule>& rules, const SceneContext& context,
    const ProfileStore& store);
bool HourInWindow(int hour, int startHour, int endHour);
} // namespace deskbrain::profiles
