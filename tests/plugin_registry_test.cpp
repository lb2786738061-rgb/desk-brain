#include "deskbrain/plugin_registry.h"
#include "test_framework.h"
using namespace deskbrain::plugins;
static Manifest Clock() {
    Manifest m;
    m.id = "com.deskbrain.clock";
    m.name = "时钟";
    m.version = "1.0.0";
    m.author = "DeskBrain";
    m.sizes = {*ParseSizeTier("medium")};
    return m;
}
int main() {
    CHECK(ParseVersion("1.2.3").has_value());
    CHECK(!ParseVersion("1.2").has_value());
    CHECK(!ParseVersion("v1.2.3").has_value());
    CHECK(CompareVersion({1,2,0}, {1,10,0}) < 0);
    CHECK(IsValidPluginId("com.example.my-clock"));
    CHECK(!IsValidPluginId("clock"));
    CHECK(!IsValidPluginId("Com.Example.Clock"));
    CHECK(!IsValidPluginId("com..clock"));
    CHECK(!IsValidPluginId("-com.example.clock"));
    CHECK(ParsePermission("network") == Permission::Network);
    CHECK(!ParsePermission("filesystem").has_value());
    CHECK(ParseSizeTier("large")->w == 4);
    CHECK(!ParseSizeTier("huge").has_value());

    Registry registry({0, 4, 0});
    CHECK(registry.Register(Clock(), Source::Builtin) == RegisterResult::Ok);
    CHECK(registry.Register(Clock(), Source::Builtin) == RegisterResult::Duplicate);
    auto bad = Clock(); bad.id = "bad";
    CHECK(registry.Register(bad, Source::ThirdParty) == RegisterResult::Invalid);
    auto future = Clock(); future.id = "com.example.future";
    future.minDeskBrain = "9.0.0";
    CHECK(registry.Register(future, Source::ThirdParty) == RegisterResult::HostTooOld);
    auto escape = Clock(); escape.id = "com.example.escape";
    escape.entry = "../secret.html";
    CHECK(!ValidateManifest(escape, {0,4,0}).empty());

    // Zero-permission default: bridge basics allowed, capabilities denied.
    CHECK(registry.CanCallBridge("com.deskbrain.clock", "theme.get"));
    CHECK(registry.CanCallBridge("com.deskbrain.clock", "system.now"));
    CHECK(!registry.CanCallBridge("com.deskbrain.clock", "network.fetch"));
    CHECK(!registry.CanCallBridge("com.deskbrain.clock", "storage.get"));
    CHECK(!registry.CanCallBridge("com.deskbrain.clock", "fs.read"));
    CHECK(!registry.CanCallBridge("com.unknown.x", "theme.get"));

    auto weather = Clock();
    weather.id = "com.deskbrain.weather";
    weather.permissions = {Permission::Network, Permission::Storage};
    CHECK(registry.Register(weather, Source::Builtin) == RegisterResult::Ok);
    CHECK(registry.CanUse("com.deskbrain.weather", Permission::Network));
    CHECK(!registry.CanUse("com.deskbrain.weather", Permission::MediaControl));
    CHECK(registry.SetEnabled("com.deskbrain.weather", false));
    CHECK(!registry.CanCallBridge("com.deskbrain.weather", "network.fetch"));
    CHECK(registry.SetEnabled("com.deskbrain.weather", true));

    // Instance placement binds to widget_layout and isolates storage.
    deskbrain::widgets::Grid grid{12, 8};
    auto first = registry.CreateInstance("com.deskbrain.clock", grid, {});
    CHECK(first.has_value() && first->placement.w == 4);
    auto second = registry.CreateInstance("com.deskbrain.clock", grid,
                                          {first->placement});
    CHECK(second.has_value() && second->instanceId != first->instanceId);
    CHECK(second->placement.x == 4);
    CHECK(Registry::StorageKey(first->instanceId, "a/b") !=
          Registry::StorageKey(second->instanceId, "a/b"));
    CHECK(Registry::StorageKey(first->instanceId, "a/b").find("a_b") !=
          std::string::npos);
    CHECK(registry.RemoveInstance(first->instanceId));
    CHECK(registry.Unregister("com.deskbrain.clock"));
    CHECK(registry.Instances().empty());
    return dbtest::Report("plugin_registry");
}
