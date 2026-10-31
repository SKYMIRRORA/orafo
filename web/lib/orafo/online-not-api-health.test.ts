import { describe, expect, it } from "vitest";
import {
  API_UNREACHABLE_FAILURE_MESSAGE,
  API_UNREACHABLE_FAILURE_TITLE,
  BROWSER_NETWORK_OFFLINE_LABEL,
  BROWSER_NETWORK_ONLINE_LABEL,
  BROWSER_OFFLINE_FAILURE_MESSAGE,
  BROWSER_OFFLINE_FAILURE_TITLE,
  BROWSER_ONLINE_NOT_API_HEALTH_DETAIL,
  browserNetworkLabel,
  browserOnlineImpliesApiHealthy,
  connectivityFailureMessage,
  connectivityFailureTitle,
  mayClaimApiHealthy,
  presentBrowserNetworkOnly,
  readBrowserNetworkSignal,
} from "./online-not-api-health";

describe("readBrowserNetworkSignal (A26-N04)", () => {
  it("maps navigator.onLine true/false and treats missing as unknown", () => {
    expect(readBrowserNetworkSignal({ onLine: true })).toBe("online");
    expect(readBrowserNetworkSignal({ onLine: false })).toBe("offline");
    expect(readBrowserNetworkSignal({})).toBe("unknown");
    expect(readBrowserNetworkSignal(null)).toBe("unknown");
    expect(readBrowserNetworkSignal(undefined)).toBe("unknown");
  });
});

describe("mayClaimApiHealthy / browserOnlineImpliesApiHealthy (A26-N04)", () => {
  it("never upgrades browser online alone into API healthy", () => {
    expect(mayClaimApiHealthy({ browserOnline: "online" })).toBe(false);
    expect(mayClaimApiHealthy({ browserOnline: true })).toBe(false);
    expect(
      mayClaimApiHealthy({ browserOnline: "online", independentApiEvidence: false }),
    ).toBe(false);
    expect(browserOnlineImpliesApiHealthy(true)).toBe(false);
    expect(browserOnlineImpliesApiHealthy("online")).toBe(false);
  });

  it("allows API healthy only with independent API evidence", () => {
    expect(mayClaimApiHealthy({ independentApiEvidence: true })).toBe(true);
    expect(
      mayClaimApiHealthy({ browserOnline: "offline", independentApiEvidence: true }),
    ).toBe(true);
    expect(mayClaimApiHealthy({ independentApiEvidence: false })).toBe(false);
    expect(mayClaimApiHealthy({})).toBe(false);
  });
});

describe("presentBrowserNetworkOnly (A26-N04)", () => {
  it("labels browser signal without claiming API / backend OK", () => {
    const online = presentBrowserNetworkOnly("online");
    expect(online.label).toBe(BROWSER_NETWORK_ONLINE_LABEL);
    expect(online.mayClaimApiHealthy).toBe(false);
    expect(online.detail).toBe(BROWSER_ONLINE_NOT_API_HEALTH_DETAIL);
    expect(online.detail).toMatch(/不能证明/);
    expect(online.detail).toMatch(/浏览器联网信号/);

    const offline = presentBrowserNetworkOnly("offline");
    expect(offline.label).toBe(BROWSER_NETWORK_OFFLINE_LABEL);
    expect(offline.mayClaimApiHealthy).toBe(false);
  });

  it("keeps browserNetworkLabel aligned", () => {
    expect(browserNetworkLabel("online")).toBe(BROWSER_NETWORK_ONLINE_LABEL);
    expect(browserNetworkLabel("offline")).toBe(BROWSER_NETWORK_OFFLINE_LABEL);
    expect(browserNetworkLabel("unknown")).toContain("未知");
  });
});

describe("connectivityFailureMessage / Title (A26-N04)", () => {
  it("narrows offline browser signal away from API-not-started claim", () => {
    expect(connectivityFailureTitle("offline")).toBe(BROWSER_OFFLINE_FAILURE_TITLE);
    expect(connectivityFailureMessage("offline")).toBe(BROWSER_OFFLINE_FAILURE_MESSAGE);
    expect(connectivityFailureMessage("offline")).not.toContain("API 已启动");
  });

  it("keeps API-unreachable wording when browser is online or unknown", () => {
    expect(connectivityFailureTitle("online")).toBe(API_UNREACHABLE_FAILURE_TITLE);
    expect(connectivityFailureTitle("unknown")).toBe(API_UNREACHABLE_FAILURE_TITLE);
    expect(connectivityFailureMessage("online")).toBe(API_UNREACHABLE_FAILURE_MESSAGE);
    expect(connectivityFailureMessage("unknown")).toBe(API_UNREACHABLE_FAILURE_MESSAGE);
    expect(connectivityFailureMessage("online", "自定义：连不上")).toBe("自定义：连不上");
  });
});
