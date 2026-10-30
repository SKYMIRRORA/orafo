import { describe, expect, it } from 'vitest';
import {
  conversationIsMemberBound,
  isMemberAgentNamespace,
  personalPrivateMutationRefused,
} from './personal-member-boundary';

describe('personal vs member client boundary', () => {
  it('detects member draft namespaces used by AgentStudio', () => {
    expect(isMemberAgentNamespace('ws:actor:member:episode_writer')).toBe(true);
    expect(isMemberAgentNamespace('ws:actor')).toBe(false);
    expect(isMemberAgentNamespace(null)).toBe(false);
  });

  it('labels member-bound conversation rows', () => {
    expect(conversationIsMemberBound('episode_writer')).toBe(true);
    expect(conversationIsMemberBound(undefined)).toBe(false);
    expect(conversationIsMemberBound('')).toBe(false);
  });

  it('returns stable refuse copy for personal-private mutations', () => {
    expect(personalPrivateMutationRefused('delete')).toContain('删除');
    expect(personalPrivateMutationRefused('fork')).toContain('另开');
    expect(personalPrivateMutationRefused('profile')).toContain('个人资料');
    expect(personalPrivateMutationRefused('memory')).toContain('个人记忆');
  });
});
