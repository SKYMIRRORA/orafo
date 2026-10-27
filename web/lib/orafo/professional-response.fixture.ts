import type { DramaPlan } from './drama-production';

// Synthetic professional RuntimeHTTP/PG response captured on 2026-10-27.
// UUIDs are deterministically replaced for portability. Actual DTO structure,
// ProductionTask states, localId dependency edges and complete reports remain.
// This source fixture contains no live credentials or user manuscript.
export function professionalResponseFixture(): DramaPlan {
  return structuredClone({
  "domainProfile": {
    "schemaVersion": 1,
    "kind": "drama-agents-v1",
    "invocationId": "b3040000-0000-4000-8000-000000000001"
  },
  "id": "b3040000-0000-4000-8000-000000000001",
  "runId": "b3040000-0000-4000-8000-000000000002",
  "revision": 4,
  "scope": {
    "workspaceId": "b3040000-0000-4000-8000-000000000003",
    "projectId": "b3040000-0000-4000-8000-000000000004",
    "branchId": "b3040000-0000-4000-8000-000000000005",
    "actorId": "b3040000-0000-4000-8000-000000000006",
    "objectIds": [
      "b3040000-0000-4000-8000-000000000007"
    ],
    "allowedTools": null,
    "allowGeneration": false
  },
  "spec": {
    "domainProfile": {
      "schemaVersion": 1,
      "kind": "drama-agents-v1",
      "invocationId": "b3040000-0000-4000-8000-000000000001"
    },
    "goal": "根据固定正文形成这一集的待审候选，保留原要求和原采用状态。",
    "maxConcurrent": 1,
    "budget": {
      "maxSteps": 15,
      "maxImages": 0,
      "maxAudio": 0,
      "maxVideos": 0,
      "maxOutputTokens": 4096,
      "maxDurationSeconds": 608
    },
    "tasks": [
      {
        "localId": "task-b3040000-0000-4000-8000-000000000001",
        "roleId": "episode_writer",
        "roleRevision": 1,
        "recipe": "provider.text",
        "targetObjectId": "b3040000-0000-4000-8000-000000000007",
        "goal": "根据固定正文形成这一集的待审候选，保留原要求和原采用状态。",
        "dependsOn": [],
        "requiresReview": true,
        "budget": {
          "maxSteps": 4,
          "maxImages": 0,
          "maxAudio": 0,
          "maxVideos": 0,
          "maxOutputTokens": 1024,
          "maxDurationSeconds": 600
        }
      },
      {
        "localId": "task-b3040000-0000-4000-8000-000000000008",
        "roleId": "script_reviewer",
        "roleRevision": 1,
        "recipe": "provider.text",
        "targetObjectId": "b3040000-0000-4000-8000-000000000007",
        "goal": "根据固定正文形成这一集的待审候选，保留原要求和原采用状态。",
        "dependsOn": [
          "task-b3040000-0000-4000-8000-000000000001"
        ],
        "requiresReview": true,
        "budget": {
          "maxSteps": 4,
          "maxImages": 0,
          "maxAudio": 0,
          "maxVideos": 0,
          "maxOutputTokens": 1024,
          "maxDurationSeconds": 600
        }
      },
      {
        "localId": "task-b3040000-0000-4000-8000-000000000009",
        "roleId": "script_reviewer",
        "roleRevision": 1,
        "recipe": "provider.text",
        "targetObjectId": "b3040000-0000-4000-8000-000000000007",
        "goal": "根据固定正文形成这一集的待审候选，保留原要求和原采用状态。",
        "dependsOn": [
          "task-b3040000-0000-4000-8000-000000000001"
        ],
        "requiresReview": true,
        "budget": {
          "maxSteps": 4,
          "maxImages": 0,
          "maxAudio": 0,
          "maxVideos": 0,
          "maxOutputTokens": 1024,
          "maxDurationSeconds": 600
        }
      }
    ]
  },
  "state": "running",
  "reason": "子任务按依赖和并发上限执行",
  "tasks": [
    {
      "id": "b3040000-0000-4000-8000-000000000010",
      "planId": "b3040000-0000-4000-8000-000000000001",
      "revision": 6,
      "generation": 2,
      "runId": "b3040000-0000-4000-8000-000000000011",
      "state": "delivered",
      "reason": "original loopback final completed",
      "spec": {
        "localId": "task-b3040000-0000-4000-8000-000000000001",
        "roleId": "episode_writer",
        "roleRevision": 1,
        "recipe": "provider.text",
        "targetObjectId": "b3040000-0000-4000-8000-000000000007",
        "goal": "根据固定正文形成这一集的待审候选，保留原要求和原采用状态。",
        "dependsOn": [],
        "requiresReview": true,
        "budget": {
          "maxSteps": 4,
          "maxImages": 0,
          "maxAudio": 0,
          "maxVideos": 0,
          "maxOutputTokens": 1024,
          "maxDurationSeconds": 600
        }
      },
      "frozen": {
        "objectId": "b3040000-0000-4000-8000-000000000007",
        "objectRevision": 2,
        "title": "真实专业方案落实原稿",
        "type": "script",
        "content": "内景·门边\n\n周拿起钥匙，摸过刻痕。\n\n",
        "properties": {
          "registeredMetadataJson": "{}"
        },
        "constraints": [
          {
            "json": "[]",
            "kind": "registered_constraints_json"
          }
        ],
        "capturedAt": "2026-10-27T03:22:11.6289516Z"
      },
      "createdAt": "2026-10-27T11:22:06.555056+08:00",
      "updatedAt": "2026-10-27T11:22:14.173461+08:00"
    },
    {
      "id": "b3040000-0000-4000-8000-000000000012",
      "planId": "b3040000-0000-4000-8000-000000000001",
      "revision": 4,
      "generation": 1,
      "runId": "b3040000-0000-4000-8000-000000000013",
      "state": "blocked",
      "reason": "DRAMA_INPUT_STALE: upstream reworked; original artifact retained",
      "spec": {
        "localId": "task-b3040000-0000-4000-8000-000000000008",
        "roleId": "script_reviewer",
        "roleRevision": 1,
        "recipe": "provider.text",
        "targetObjectId": "b3040000-0000-4000-8000-000000000007",
        "goal": "根据固定正文形成这一集的待审候选，保留原要求和原采用状态。",
        "dependsOn": [
          "task-b3040000-0000-4000-8000-000000000001"
        ],
        "requiresReview": true,
        "budget": {
          "maxSteps": 4,
          "maxImages": 0,
          "maxAudio": 0,
          "maxVideos": 0,
          "maxOutputTokens": 1024,
          "maxDurationSeconds": 600
        }
      },
      "frozen": {
        "objectId": "b3040000-0000-4000-8000-000000000007",
        "objectRevision": 2,
        "title": "真实专业方案落实原稿",
        "type": "script",
        "content": "内景·门边\n\n周拿起钥匙，摸过刻痕。\n\n",
        "properties": {
          "registeredMetadataJson": "{}"
        },
        "constraints": [
          {
            "json": "[]",
            "kind": "registered_constraints_json"
          }
        ],
        "capturedAt": "2026-10-27T03:22:08.7658521Z"
      },
      "createdAt": "2026-10-27T11:22:08.883022+08:00",
      "updatedAt": "2026-10-27T11:22:11.532899+08:00"
    },
    {
      "id": "b3040000-0000-4000-8000-000000000014",
      "planId": "b3040000-0000-4000-8000-000000000001",
      "revision": 3,
      "generation": 1,
      "runId": "b3040000-0000-4000-8000-000000000015",
      "state": "delivered",
      "reason": "original loopback final completed",
      "spec": {
        "localId": "task-b3040000-0000-4000-8000-000000000009",
        "roleId": "script_reviewer",
        "roleRevision": 1,
        "recipe": "provider.text",
        "targetObjectId": "b3040000-0000-4000-8000-000000000007",
        "goal": "根据固定正文形成这一集的待审候选，保留原要求和原采用状态。",
        "dependsOn": [
          "task-b3040000-0000-4000-8000-000000000001"
        ],
        "requiresReview": true,
        "budget": {
          "maxSteps": 4,
          "maxImages": 0,
          "maxAudio": 0,
          "maxVideos": 0,
          "maxOutputTokens": 1024,
          "maxDurationSeconds": 600
        }
      },
      "frozen": {
        "objectId": "b3040000-0000-4000-8000-000000000007",
        "objectRevision": 2,
        "title": "真实专业方案落实原稿",
        "type": "script",
        "content": "内景·门边\n\n周拿起钥匙，摸过刻痕。\n\n",
        "properties": {
          "registeredMetadataJson": "{}"
        },
        "constraints": [
          {
            "json": "[]",
            "kind": "registered_constraints_json"
          }
        ],
        "capturedAt": "2026-10-27T03:22:14.2746167Z"
      },
      "createdAt": "2026-10-27T11:22:14.405047+08:00",
      "updatedAt": "2026-10-27T11:22:17.641904+08:00"
    }
  ],
  "artifacts": [
    {
      "id": "b3040000-0000-4000-8000-000000000016",
      "taskId": "b3040000-0000-4000-8000-000000000010",
      "generation": 1,
      "runId": "b3040000-0000-4000-8000-000000000017",
      "kind": "drama.role.result",
      "refs": [],
      "report": {
        "inputDigest": "a3041cba54e51e3fde60e17ad58e60b7fa8ba9971f6bb1c5e64907ae6d0efed3",
        "payload": {
          "dialogueNotes": [
            {
              "intent": "请求信任",
              "speaker": "林",
              "suggestedLine": "先替我收好，明早我会解释。"
            }
          ],
          "episodeObjective": "通过钥匙交接推进信任关系",
          "evidence": {
            "readReceiptIds": [
              "review-read-professional-source"
            ],
            "sourceRefIds": [
              "professional-source"
            ]
          },
          "kind": "professional_episode_writing_plan",
          "limitations": [],
          "sceneBeats": [
            {
              "goal": "完成秘密交接",
              "scene": "雨夜门廊",
              "turn": "周询问钥匙来历"
            }
          ],
          "summary": "基于固定输入的分集场次与对白写作方案，待人工复核。"
        },
        "schemaVersion": 1,
        "taskType": "professional.episode_writer",
        "unresolved": []
      },
      "checks": [
        "strict_role_result_schema",
        "frozen_input_digest",
        "candidate_only_not_adopted"
      ],
      "contractPassed": true,
      "sourceRevision": 2,
      "disposition": "delivered",
      "createdAt": "2026-10-27T11:22:08.663572+08:00"
    },
    {
      "id": "b3040000-0000-4000-8000-000000000018",
      "taskId": "b3040000-0000-4000-8000-000000000012",
      "generation": 1,
      "runId": "b3040000-0000-4000-8000-000000000013",
      "kind": "drama.role.result",
      "refs": [],
      "report": {
        "inputDigest": "9460c4cead83627f74f9b0cb0c269fa07c5b9905b4cc5fe3e9a633c347d38724",
        "payload": {
          "candidateReview": {
            "resolutions": [],
            "reviewedRefId": "candidate-source",
            "reviewerTaskType": "professional.script_reviewer",
            "schemaVersion": 1,
            "subjectTaskType": "professional.episode_writer"
          },
          "evidence": {
            "readReceiptIds": [
              "review-read-professional-source",
              "review-read-candidate-source"
            ],
            "sourceRefIds": [
              "professional-source",
              "candidate-source"
            ]
          },
          "findings": [
            {
              "code": "PROFESSIONAL_EPISODE_REVISION",
              "findingId": "turn-issue",
              "issue": "交接动机需要更明确的可见线索",
              "location": "/sceneBeats/0/turn",
              "path": "/sceneBeats/0/turn",
              "recheckRule": "实际读取返工后同一字段，并核对与来源一致。",
              "severity": "warning",
              "sourceRefId": "candidate-source",
              "suggestedRevision": "只调整定位字段，保留其他创作方案"
            },
            {
              "code": "PROFESSIONAL_EPISODE_REVISION",
              "findingId": "dialogue-issue",
              "issue": "交接动机需要更明确的可见线索",
              "location": "/dialogueNotes/0/suggestedLine",
              "path": "/dialogueNotes/0/suggestedLine",
              "recheckRule": "实际读取返工后同一字段，并核对与来源一致。",
              "severity": "warning",
              "sourceRefId": "candidate-source",
              "suggestedRevision": "只调整定位字段，保留其他创作方案"
            }
          ],
          "kind": "professional_script_review",
          "limitations": [],
          "recheckPlan": [
            "独立核对新增线索与原文是否相容"
          ],
          "reviewCriteria": [
            "人物动机与交接因果有来源"
          ],
          "summary": "基于固定输入的剧本文字审阅与复验建议，待人工复核。"
        },
        "schemaVersion": 1,
        "taskType": "professional.script_reviewer",
        "unresolved": []
      },
      "checks": [
        "strict_role_result_schema",
        "frozen_input_digest",
        "candidate_only_not_adopted"
      ],
      "contractPassed": true,
      "sourceRevision": 2,
      "disposition": "delivered",
      "createdAt": "2026-10-27T11:22:11.532899+08:00"
    },
    {
      "id": "b3040000-0000-4000-8000-000000000019",
      "taskId": "b3040000-0000-4000-8000-000000000010",
      "generation": 2,
      "runId": "b3040000-0000-4000-8000-000000000011",
      "kind": "drama.role.result",
      "refs": [],
      "report": {
        "inputDigest": "1cc57ec2f80f09ae8ab6bff8488ac8c0b8f627b3daae04b7d617d2d518cb4836",
        "payload": {
          "dialogueNotes": [
            {
              "intent": "请求信任",
              "speaker": "林",
              "suggestedLine": "这道刻痕和门锁一样，告诉我是谁交给你的。"
            }
          ],
          "episodeObjective": "通过钥匙交接推进信任关系",
          "evidence": {
            "readReceiptIds": [
              "review-read-professional-source",
              "review-read-professional-previous"
            ],
            "sourceRefIds": [
              "professional-source",
              "professional-previous"
            ]
          },
          "kind": "professional_episode_writing_plan",
          "limitations": [],
          "sceneBeats": [
            {
              "goal": "完成秘密交接",
              "scene": "雨夜门廊",
              "turn": "周看到钥匙上与门锁相同的刻痕，停手追问来源"
            }
          ],
          "summary": "基于固定输入的分集场次与对白写作方案，待人工复核。"
        },
        "schemaVersion": 1,
        "taskType": "professional.episode_writer",
        "unresolved": []
      },
      "checks": [
        "strict_role_result_schema",
        "frozen_input_digest",
        "candidate_only_not_adopted"
      ],
      "contractPassed": true,
      "sourceRevision": 2,
      "disposition": "delivered",
      "createdAt": "2026-10-27T11:22:14.173461+08:00"
    },
    {
      "id": "b3040000-0000-4000-8000-000000000020",
      "taskId": "b3040000-0000-4000-8000-000000000014",
      "generation": 1,
      "runId": "b3040000-0000-4000-8000-000000000015",
      "kind": "drama.role.result",
      "refs": [],
      "report": {
        "inputDigest": "223d93499e708ee30b0403c76d81bf5c9e288b847f3809b2d1064ee52cc1913f",
        "payload": {
          "candidateReview": {
            "resolutions": [
              {
                "evidence": "实际读取当前专业分集候选，该定位字段已补清可见线索与对白。",
                "findingId": "b3040000-0000-4000-8000-000000000021",
                "outcome": "supported",
                "path": "/dialogueNotes/0/suggestedLine"
              },
              {
                "evidence": "实际读取当前专业分集候选，该定位字段已补清可见线索与对白。",
                "findingId": "b3040000-0000-4000-8000-000000000022",
                "outcome": "supported",
                "path": "/sceneBeats/0/turn"
              }
            ],
            "reviewedRefId": "candidate-source",
            "reviewerTaskType": "professional.script_reviewer",
            "schemaVersion": 1,
            "subjectTaskType": "professional.episode_writer"
          },
          "evidence": {
            "readReceiptIds": [
              "review-read-professional-source",
              "review-read-candidate-source"
            ],
            "sourceRefIds": [
              "professional-source",
              "candidate-source"
            ]
          },
          "findings": [],
          "kind": "professional_script_review",
          "limitations": [],
          "recheckPlan": [
            "独立核对新增线索与原文是否相容"
          ],
          "reviewCriteria": [
            "人物动机与交接因果有来源"
          ],
          "summary": "基于固定输入的剧本文字审阅与复验建议，待人工复核。"
        },
        "schemaVersion": 1,
        "taskType": "professional.script_reviewer",
        "unresolved": []
      },
      "checks": [
        "strict_role_result_schema",
        "frozen_input_digest",
        "candidate_only_not_adopted"
      ],
      "contractPassed": true,
      "sourceRevision": 2,
      "disposition": "delivered",
      "createdAt": "2026-10-27T11:22:17.641904+08:00"
    }
  ],
  "inputs": [],
  "handoffs": [],
  "createdAt": "2026-10-27T11:22:06.555056+08:00"
});
}
