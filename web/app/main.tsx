import "@/lib/browser-crypto";
import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { AuthGate } from "@/components/auth-gate";
import CampaignLanding from "@/components/campaign-landing";
import InviteAccept from "@/components/invite-accept";
import CommunityEntry from "@/components/community-entry";
import { communityRoute } from "@/lib/orafo/community-routing";
import App from "./page";
import { applyStoredAppearance } from "@/lib/orafo/account-controls";
import "./globals.css";

applyStoredAppearance();

const root = document.getElementById("root");
if (!root) throw new Error("缺少挂载节点 #root");

const path = window.location.pathname.replace(/\/+$/, "") || "/";
const landing = path === "/lp" || path.startsWith("/lp/");
const invite = path === "/invite";

function RootRoute() {
  const [hash, setHash] = useState(window.location.hash);
  useEffect(() => {
    const changed = () => setHash(window.location.hash);
    window.addEventListener("hashchange", changed);
    window.addEventListener("popstate", changed);
    return () => { window.removeEventListener("hashchange", changed); window.removeEventListener("popstate", changed); };
  }, []);
  const route = communityRoute(hash);
  return landing ? <CampaignLanding /> : invite ? <InviteAccept /> : route !== null ? <CommunityEntry route={route} /> : <AuthGate><App /></AuthGate>;
}

createRoot(root).render(
  <StrictMode>
    <RootRoute />
  </StrictMode>,
);
