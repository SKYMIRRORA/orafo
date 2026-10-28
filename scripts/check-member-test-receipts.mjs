import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

export const memberTests = Object.freeze({
  pure: [
    'orafo/internal/creativeteam::TestMemberConversationPolicyOnlyRegisteredBoundedTools',
    'orafo/internal/harness::TestMemberBindingCannotExpandToolsMemoryOrReplacePrompt',
    'orafo/internal/harness::TestMemberHTTPRequiresDeveloperBeforeStorage',
    'orafo/internal/httpapi::TestFeatureProgressDeveloperSessionOnly',
    'orafo/internal/httpapi::TestFeatureProgressOwnerRoleDoesNotReplaceDeveloper',
  ],
  postgres: [
    'orafo/internal/harness::TestMemberConversationPGDurableRoleHistoryAndOriginalID',
    'orafo/internal/harness::TestMemberConversationPGDisableAndDeveloperRevokeDuringMeterWait',
    'orafo/internal/harness::TestMemberConversationPGUnknownRecoveryOnlyOriginalIdentity',
    'orafo/internal/harness::TestMemberConversationPGSourceChangeBlocksInheritedRead',
    'orafo/internal/harness::TestMemberChildPGImageInFlightRevocationDoesNotPublish',
    'orafo/internal/harness::TestMemberChildPGSandboxRevocationAndOriginalRecovery',
  ],
  live: ['orafo/internal/httpapi::TestMemberAgentBrowserFixturePG'],
  billing: [
    "orafo/internal/gateway::TestClassifyAPIKey",
    "orafo/internal/gateway::TestKeyHostCompatibleDashScope",
    "orafo/internal/gateway::TestMiniMaxModelSupportsSubscription",
    "orafo/internal/gateway::TestDualTrackOrderedSubscriptionFirst",
    "orafo/internal/gateway::TestDualTrackOrderedVideoPreferPaygo",
    "orafo/internal/gateway::TestDualTrackDashScopeSpeechPrefersTokenPlan",
    "orafo/internal/gateway::TestFailoverWorthy",
    "orafo/internal/gateway::TestRunBillingFailoverRetriesPaygo",
    "orafo/internal/gateway::TestRunBillingFailoverStopsOnNonWorthy",
    "orafo/internal/gateway::TestResolveMiniMaxTrackClassifiesPrimary",
    "orafo/internal/gateway::TestResolveDashScopeSpeechTrackKeepsHostsApart",
    "orafo/internal/gateway::TestBillingReadOnlyClassifiersKeepVendorsSeparate",
    "orafo/internal/gateway::TestSingleBillingKeyOnlyDoesNotInventEndpointOrModel",
    "orafo/internal/gateway::TestSingleBillingFactoryPreservesOriginalChannels",
    "orafo/internal/gateway::TestSingleBillingUnknownNeverDispatchesSecondTrack",
    "orafo/internal/gateway::TestSingleBillingEmptyAudioNeverDispatchesSecondTrack",
    "orafo/internal/gateway::TestSingleBillingReceiptRestartsOnOriginalAccount",
    "orafo/internal/gateway::TestSingleBillingCatalogReportsOnlyReadyLegacyChannel",
    "orafo/internal/gateway::TestSingleBillingProductionDoesNotCallDualTrackHelpers",
    "orafo/internal/httpapi::TestRuntimeModelProjectionMatchesRealDTO",
    "orafo/internal/httpapi::TestRuntimeModelBillingSchemaIsOptionalSingleChannel",
  ],
  decision: [
    'orafo/internal/gateway::TestSystemOneChoiceNoulScore',
    'orafo/internal/gateway::TestSystemOneRejectsLocallyAndJevPath',
    'orafo/internal/gateway::TestDecisionConfigurationRequiresExplicitEnableAndEndpoint',
    'orafo/internal/gateway::TestChooseHelper',
    'orafo/internal/gateway::TestDecisionEnabledFlag',
    'orafo/internal/gateway::TestDecisionDefaultOffAndTTSKeyOnlyNeverDispatch',
    'orafo/internal/gateway::TestDecisionDisabledMetadataAndRuntimeCapabilitiesNeverDispatch',
    'orafo/internal/harness::TestDecideFallsBackWhenUnavailable',
    'orafo/internal/harness::TestDecisionOrchestrationUnavailableKeepsOriginalOrderAndZeroWire',
    'orafo/internal/harness::TestProductionDecisionCallsitesStayOnOriginalRunPath',
  ],
});

export function verifyMemberTestReceipts(kind, rows) {
  const required = memberTests[kind];
  if (!required || !Array.isArray(rows)) throw Error('An exact member test receipt group is required.');
  const passed = rows.filter(row => row.Action === 'pass' && row.Test && !row.Test.includes('/')).map(row => `${row.Package}::${row.Test}`);
  const missing = required.filter(test => passed.filter(value => value === test).length !== 1);
  const skipped = rows.filter(row => row.Action === 'skip');
  const failed = rows.filter(row => row.Action === 'fail');
  if (passed.length !== required.length || missing.length || skipped.length || failed.length) throw Error(JSON.stringify({ kind, required: required.length, passed, missing, skipped, failed }));
  return { kind, requiredTopLevel: required.length, passedTopLevel: passed.length, passedIncludingChildren: rows.filter(row => row.Action === 'pass' && row.Test).length, skipped: 0, failed: 0 };
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const rows = fs.readFileSync(process.argv[3], 'utf8').trim().split(/\r?\n/).filter(Boolean).map(line => JSON.parse(line));
  console.log(JSON.stringify(verifyMemberTestReceipts(process.argv[2], rows)));
}
