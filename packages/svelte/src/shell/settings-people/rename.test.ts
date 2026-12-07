import { describe, expect, it } from 'vitest';

import {
  displayNameProblem,
  foldUsername,
  renameOf,
  usernameProblem,
} from './rename';

describe('rename checks', () => {
  it('folds a username the way the core stores it', () => {
    expect(foldUsername('  Ada@Example.COM ')).toBe('ada@example.com');
  });

  it('refuses what the core refuses, and nothing else', () => {
    const taken = ['grace@example.com'];
    expect(usernameProblem('   ', taken)).toBe(
      'settingsPeople.add.missingUsername',
    );
    expect(usernameProblem('two words', taken)).toBe(
      'settingsPeople.rename.spaceInUsername',
    );
    expect(usernameProblem('a'.repeat(255), taken)).toBe(
      'settingsPeople.rename.longUsername',
    );
    // Bytes, not characters: 128 two-byte letters are 256 bytes.
    expect(usernameProblem('č'.repeat(128), taken)).toBe(
      'settingsPeople.rename.longUsername',
    );
    expect(usernameProblem('GRACE@example.com', taken)).toBe(
      'settingsPeople.add.taken',
    );
    expect(usernameProblem('a'.repeat(254), taken)).toBeUndefined();
    expect(usernameProblem('ada@example.com', taken)).toBeUndefined();
  });

  it('bounds the display name in bytes', () => {
    expect(displayNameProblem('d'.repeat(128))).toBeUndefined();
    expect(displayNameProblem('d'.repeat(129))).toBe(
      'settingsPeople.rename.longDisplayName',
    );
    expect(displayNameProblem('')).toBeUndefined();
  });

  it('sends only what changed, and nothing when nothing did', () => {
    expect(renameOf('ada@x', '', 'ada@x', '')).toBeUndefined();
    expect(renameOf('ada@x', 'Ada', ' ada@x ', 'Ada ')).toBeUndefined();
    expect(renameOf('ada@x', 'Ada', 'Ada@x', 'Ada')).toEqual({
      username: 'Ada@x',
    });
    expect(renameOf('ada@x', 'Ada', 'ada@x', '')).toEqual({
      display_name: '',
    });
    expect(renameOf('ada@x', '', 'l@x', 'Lovelace')).toEqual({
      username: 'l@x',
      display_name: 'Lovelace',
    });
  });
});
