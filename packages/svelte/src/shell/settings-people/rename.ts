// The checks a rename passes before it is sent. They are the core's own
// (internal/platform/auth/local): a username is folded by trimming and
// lowering its case, is 1 to 254 bytes and holds no whitespace; a display
// name is at most 128 bytes, and empty takes the username.
import type { AccountRename } from '../../data';

export const MAX_USERNAME_BYTES = 254;
export const MAX_DISPLAY_NAME_BYTES = 128;

const encoder = new TextEncoder();

/** Bytes, as the core counts them, and not UTF-16 units. */
const bytes = (text: string): number => encoder.encode(text).length;

/** The one spelling the core stores and compares a username in. */
export const foldUsername = (raw: string): string => raw.trim().toLowerCase();

/** The catalogue key of what is wrong with a username, or undefined. */
export const usernameProblem = (
  raw: string,
  taken: readonly string[],
): string | undefined => {
  const folded = foldUsername(raw);
  if (folded === '') return 'settingsPeople.add.missingUsername';
  if (/[ \t\r\n]/.test(folded)) return 'settingsPeople.rename.spaceInUsername';
  if (bytes(folded) > MAX_USERNAME_BYTES) {
    return 'settingsPeople.rename.longUsername';
  }
  if (taken.some((held) => foldUsername(held) === folded)) {
    return 'settingsPeople.add.taken';
  }

  return undefined;
};

/** The catalogue key of what is wrong with a display name, or undefined. */
export const displayNameProblem = (raw: string): string | undefined =>
  bytes(raw.trim()) > MAX_DISPLAY_NAME_BYTES
    ? 'settingsPeople.rename.longDisplayName'
    : undefined;

/**
 * The body to send: only the fields that changed. Undefined when nothing did,
 * so an unchanged dialog sends no request.
 */
export const renameOf = (
  currentUsername: string,
  currentDisplay: string,
  username: string,
  displayName: string,
): AccountRename | undefined => {
  const change: AccountRename = {};
  if (username.trim() !== currentUsername) change.username = username.trim();
  if (displayName.trim() !== currentDisplay) {
    change.display_name = displayName.trim();
  }

  return change.username === undefined && change.display_name === undefined
    ? undefined
    : change;
};
