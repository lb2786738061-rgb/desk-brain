#include "deskbrain/profiles.h"
#include <algorithm>
#include <cctype>
namespace deskbrain::profiles {
namespace {
std::string Escape(const std::string& s) {
    std::string out;
    for (char c : s) {
        if (c == '"' || c == '\\') { out += '\\'; out += c; }
        else if (c == '\n') out += "\\n";
        else out += c;
    }
    return out;
}
std::optional<std::string> StringField(const std::string& json,
                                       const std::string& key,
                                       std::size_t from = 0) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle, from);
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return std::nullopt;
    pos = json.find('"', pos);
    if (pos == std::string::npos) return std::nullopt;
    std::string out;
    for (std::size_t i = pos + 1; i < json.size(); ++i) {
        if (json[i] == '\\' && i + 1 < json.size()) {
            const char next = json[++i];
            out += next == 'n' ? '\n' : next;
            continue;
        }
        if (json[i] == '"') return out;
        out += json[i];
    }
    return std::nullopt;
}
bool BoolField(const std::string& json, const std::string& key,
               std::size_t from = 0) {
    const std::string needle = "\"" + key + "\"";
    auto pos = json.find(needle, from);
    if (pos == std::string::npos) return false;
    pos = json.find(':', pos + needle.size());
    if (pos == std::string::npos) return false;
    const std::string rest = json.substr(pos + 1, 16);
    return rest.find("true") != std::string::npos &&
           rest.find("false") == std::string::npos;
}
// Substring of the balanced {...} starting at `open` (string-aware).
std::optional<std::string> BalancedObject(const std::string& json,
                                          std::size_t open) {
    if (open >= json.size() || json[open] != '{') return std::nullopt;
    int depth = 0;
    bool inString = false;
    for (std::size_t i = open; i < json.size(); ++i) {
        const char c = json[i];
        if (inString) {
            if (c == '\\') ++i;
            else if (c == '"') inString = false;
            continue;
        }
        if (c == '"') inString = true;
        else if (c == '{') ++depth;
        else if (c == '}' && --depth == 0)
            return json.substr(open, i - open + 1);
    }
    return std::nullopt;
}
} // namespace

bool IsValidProfileId(const std::string& id) {
    if (id.empty() || id.size() > 48) return false;
    if (id.front() == '-' || id.back() == '-') return false;
    for (char c : id)
        if (!(std::islower(static_cast<unsigned char>(c)) ||
              std::isdigit(static_cast<unsigned char>(c)) || c == '-'))
            return false;
    return true;
}
std::vector<Profile> BuiltinProfiles() {
    std::vector<Profile> out;
    {
        Profile p;
        p.id = "daily"; p.name = "日常"; p.builtin = true;
        out.push_back(p);
    }
    {
        Profile p;
        p.id = "work"; p.name = "工作"; p.builtin = true;
        p.settings.themeId = "graphite-gold";
        p.settings.animationLevel = "reduced";
        p.settings.dynamicWallpaper = false;
        p.settings.organizerAutoClassify = true;
        p.settings.mediaShowLyrics = false;
        p.widgetLayoutId = "work";
        p.fenceLayoutId = "work";
        out.push_back(p);
    }
    {
        Profile p;
        p.id = "game"; p.name = "游戏"; p.builtin = true;
        p.settings.themeId = "neon-night";
        p.settings.performanceMode = "performance";
        p.settings.fpsCap = 144;
        p.settings.dynamicWallpaper = false;
        p.settings.wallpaperPauseFullscreen = true;
        p.settings.islandFullscreenHide = true;
        p.settings.islandShowMusic = false;
        p.settings.widgetsEnabled = false;
        p.widgetLayoutId = "game";
        p.fenceLayoutId = "game";
        out.push_back(p);
    }
    {
        Profile p;
        p.id = "minimal"; p.name = "极简"; p.builtin = true;
        p.settings.themeId = "paper-light";
        p.settings.darkMode = "light";
        p.settings.dockShowRunning = false;
        p.settings.dockMagnification = false;
        p.settings.widgetsEnabled = false;
        p.settings.organizerEnabled = false;
        p.settings.dynamicIsland = false;
        p.settings.animationLevel = "off";
        p.settings.reduceMotion = true;
        p.widgetLayoutId = "minimal";
        p.fenceLayoutId = "minimal";
        out.push_back(p);
    }
    return out;
}
ProfileStore::ProfileStore() : profiles_(BuiltinProfiles()) {}
const Profile* ProfileStore::Find(const std::string& id) const {
    for (const auto& p : profiles_)
        if (p.id == id) return &p;
    return nullptr;
}
bool ProfileStore::Add(Profile profile) {
    if (!IsValidProfileId(profile.id) || profile.name.empty() ||
        Find(profile.id))
        return false;
    profile.builtin = false;
    profile.settings = settings::Clamp(profile.settings);
    profiles_.push_back(std::move(profile));
    return true;
}
bool ProfileStore::Duplicate(const std::string& sourceId,
                             const std::string& newId,
                             const std::string& newName) {
    const Profile* source = Find(sourceId);
    if (!source || newName.empty()) return false;
    Profile copy = *source;
    copy.id = newId;
    copy.name = newName;
    return Add(std::move(copy));
}
bool ProfileStore::Rename(const std::string& id, const std::string& newName) {
    if (newName.empty()) return false;
    for (auto& p : profiles_)
        if (p.id == id) { p.name = newName; return true; }
    return false;
}
bool ProfileStore::Remove(const std::string& id) {
    if (id == activeId_) return false; // current profile is protected
    const auto it = std::find_if(profiles_.begin(), profiles_.end(),
                                 [&](const Profile& p) { return p.id == id; });
    if (it == profiles_.end() || it->builtin) return false;
    profiles_.erase(it);
    return true;
}
std::optional<settings::Settings> ProfileStore::Switch(
    const std::string& id, const settings::Settings& currentSettings) {
    const Profile* target = Find(id);
    if (!target) return std::nullopt;
    for (auto& p : profiles_)
        if (p.id == activeId_)
            p.settings = settings::Clamp(currentSettings);
    activeId_ = id;
    return settings::Clamp(target->settings);
}
std::string ProfileStore::Serialize() const {
    std::string out = "{\n  \"activeId\": \"" + Escape(activeId_) +
                      "\",\n  \"profiles\": [";
    for (std::size_t i = 0; i < profiles_.size(); ++i) {
        const auto& p = profiles_[i];
        if (i) out += ",";
        out += "\n    {\"id\": \"" + Escape(p.id) + "\", \"name\": \"" +
               Escape(p.name) + "\", \"builtin\": " +
               (p.builtin ? "true" : "false") +
               ", \"widgetLayoutId\": \"" + Escape(p.widgetLayoutId) +
               "\", \"fenceLayoutId\": \"" + Escape(p.fenceLayoutId) +
               "\", \"settings\": " + settings::Serialize(p.settings) + "}";
    }
    out += profiles_.empty() ? "]\n}\n" : "\n  ]\n}\n";
    return out;
}
std::optional<ProfileStore> ProfileStore::Parse(const std::string& json) {
    const auto begin = json.find("\"profiles\"");
    if (begin == std::string::npos) return std::nullopt;
    ProfileStore store;
    store.profiles_.clear();
    std::size_t pos = json.find('[', begin);
    if (pos == std::string::npos) return std::nullopt;
    while (true) {
        const auto open = json.find('{', pos);
        const auto closeBracket = json.find(']', pos);
        if (open == std::string::npos ||
            (closeBracket != std::string::npos && closeBracket < open))
            break;
        const auto object = BalancedObject(json, open);
        if (!object) break;
        Profile p;
        p.id = StringField(*object, "id").value_or("");
        p.name = StringField(*object, "name").value_or("");
        p.builtin = BoolField(*object, "builtin");
        p.widgetLayoutId =
            StringField(*object, "widgetLayoutId").value_or("default");
        p.fenceLayoutId =
            StringField(*object, "fenceLayoutId").value_or("default");
        if (const auto settingsAt = object->find("\"settings\"");
            settingsAt != std::string::npos) {
            if (const auto settingsObject =
                    BalancedObject(*object, object->find('{', settingsAt)))
                p.settings = settings::ParseAndMigrate(*settingsObject);
        }
        if (IsValidProfileId(p.id) && !p.name.empty() && !store.Find(p.id))
            store.profiles_.push_back(p);
        pos = open + object->size();
    }
    if (store.profiles_.empty()) return std::nullopt;
    store.activeId_ = StringField(json, "activeId").value_or("daily");
    if (!store.Find(store.activeId_))
        store.activeId_ = store.profiles_.front().id;
    return store;
}
bool HourInWindow(int hour, int startHour, int endHour) {
    hour = ((hour % 24) + 24) % 24;
    startHour = ((startHour % 24) + 24) % 24;
    endHour = ((endHour % 24) + 24) % 24;
    if (startHour == endHour) return false; // empty window
    if (startHour < endHour) return hour >= startHour && hour < endHour;
    return hour >= startHour || hour < endHour; // wraps midnight
}
std::optional<std::string> EvaluateScene(const std::vector<SceneRule>& rules,
                                         const SceneContext& context,
                                         const ProfileStore& store) {
    const auto pick = [&](Scene scene) -> std::optional<std::string> {
        for (const auto& rule : rules)
            if (rule.enabled && rule.scene == scene &&
                store.Find(rule.profileId))
                return rule.profileId;
        return std::nullopt;
    };
    if (context.fullscreenApp)
        if (const auto id = pick(Scene::FullscreenGame)) return id;
    if (context.presenting)
        if (const auto id = pick(Scene::Presentation)) return id;
    if (context.onBattery)
        if (const auto id = pick(Scene::BatterySaver)) return id;
    for (const auto& rule : rules)
        if (rule.enabled && rule.scene == Scene::Scheduled &&
            HourInWindow(context.hour, rule.startHour, rule.endHour) &&
            store.Find(rule.profileId))
            return rule.profileId;
    return std::nullopt;
}
} // namespace deskbrain::profiles
