import { describe, expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import type { AccountRename } from '../../data';
import { describeFault } from '../../i18n';
import { expectNoViolations } from '../../test/axe';
import { usernameTaken } from './people.fixtures';
import RenamePersonDialog from './rename-person-dialog.svelte';
import type { PersonRow } from './types';

const person: PersonRow = {
  id: 'jana',
  username: 'jana@printfarm.example',
  displayName: 'Jana Dvořáková',
  role: 'admin',
  createdAt: '2026-02-14T08:05:00Z',
  isSelf: false,
  isLastAdmin: false,
};

const taken = ['operator@printfarm.example'];

const mount = (
  overrides: Partial<{
    busy: boolean;
    fault: ReturnType<typeof describeFault>;
  }>,
  sent: AccountRename[] = [],
) =>
  render(RenamePersonDialog, {
    props: {
      person,
      taken,
      busy: false,
      onOpenChange: () => undefined,
      onRename: (change: AccountRename) => {
        sent.push(change);
      },
      ...overrides,
    },
  });

const submit = () => page.getByRole('button', { name: 'Rename', exact: true });

describe('RenamePersonDialog', () => {
  it('starts from the person and sends nothing until something changed', async () => {
    await mount({});

    await expect
      .element(page.getByRole('textbox', { name: 'Username' }))
      .toHaveValue('jana@printfarm.example');
    await expect
      .element(page.getByRole('textbox', { name: 'Display name' }))
      .toHaveValue('Jana Dvořáková');
    await expect.element(submit()).toBeDisabled();
  });

  it('refuses a username another account holds, in any case', async () => {
    await mount({});

    await page
      .getByRole('textbox', { name: 'Username' })
      .fill('OPERATOR@printfarm.example');

    await expect
      .element(page.getByText('That username already has an account.'))
      .toBeVisible();
    await expect.element(submit()).toBeDisabled();
  });

  it('refuses a username with a space or over the byte limit', async () => {
    await mount({});
    const username = page.getByRole('textbox', { name: 'Username' });

    await username.fill('two words');
    await expect
      .element(page.getByText('A username has no spaces.'))
      .toBeVisible();

    await username.fill('a'.repeat(255));
    await expect
      .element(page.getByText('A username is at most 254 bytes.'))
      .toBeVisible();
    await expect.element(submit()).toBeDisabled();
  });

  it('accepts a change of case to the person’s own name, and sends only it', async () => {
    const sent: AccountRename[] = [];
    await mount({}, sent);

    await page
      .getByRole('textbox', { name: 'Username' })
      .fill('Jana@PrintFarm.example');
    await submit().click();

    await expect
      .poll(() => sent)
      .toEqual([{ username: 'Jana@PrintFarm.example' }]);
  });

  it('sends an emptied display name as empty, which takes the username', async () => {
    const sent: AccountRename[] = [];
    await mount({}, sent);

    await page.getByRole('textbox', { name: 'Display name' }).fill('');
    await submit().click();

    await expect.poll(() => sent).toEqual([{ display_name: '' }]);
  });

  it('blocks the send while a write is in flight', async () => {
    const sent: AccountRename[] = [];
    await mount({ busy: true }, sent);

    await page.getByRole('textbox', { name: 'Username' }).fill('new@x.example');
    await expect.element(submit()).toBeDisabled();
    await submit().click({ force: true });
    expect(sent).toEqual([]);
    expect(document.body.querySelector('form')?.getAttribute('aria-busy')).toBe(
      'true',
    );
  });

  it('draws the core’s refusal by its code', async () => {
    await mount({ fault: describeFault(usernameTaken) });

    await expect
      .element(page.getByText('An account already holds that username'))
      .toBeVisible();
    await expect
      .element(page.getByText('core.auth/ACCOUNT_EXISTS'))
      .toBeVisible();
  });

  it('has nothing axe refuses', async () => {
    await mount({});

    await expectNoViolations(document.body);
  });
});
