<!--
  The panel that renames one person: the username they sign in with and the
  name a page shows. The checks are the core's, so a name the core would
  refuse is refused here before the send, and a refusal that still comes back
  is drawn by its code.

  The screen mounts it once per opening, so the fields start from the person
  every time and a draft never comes back.
-->
<script lang="ts">
  import { untrack } from 'svelte';

  import type { AccountRename } from '../../data';
  import { type FaultText, t } from '../../i18n';
  import {
    Button,
    Dialog,
    DialogClose,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
    FaultAlert,
    Field,
    Input,
  } from '../../primitives';
  import { displayNameProblem, renameOf, usernameProblem } from './rename';
  import type { PersonRow } from './types';

  let {
    person,
    taken,
    busy,
    fault,
    onOpenChange,
    onRename,
  }: {
    person: PersonRow;
    /** The usernames other accounts hold. The person's own is not in it. */
    taken: readonly string[];
    busy: boolean;
    /** What the core answered to the last attempt, drawn by its code. */
    fault?: FaultText | undefined;
    onOpenChange: (open: boolean) => void;
    onRename: (change: AccountRename) => void;
  } = $props();

  // A display name that only repeats the username is shown empty: left so,
  // it keeps following the username.
  const initialDisplay = untrack(() =>
    person.displayName === person.username ? '' : person.displayName,
  );

  let username = $state(untrack(() => person.username));
  let displayName = $state(initialDisplay);

  const usernameKey = $derived(usernameProblem(username, taken));
  const displayKey = $derived(displayNameProblem(displayName));
  const change = $derived(
    renameOf(person.username, initialDisplay, username, displayName),
  );

  const blocked = $derived(
    busy ||
      usernameKey !== undefined ||
      displayKey !== undefined ||
      change === undefined,
  );

  const submit = (event: SubmitEvent): void => {
    event.preventDefault();
    if (blocked || change === undefined) return;
    onRename(change);
  };
</script>

<Dialog open {onOpenChange}>
  <DialogContent>
    <form class="flex flex-col gap-4" onsubmit={submit} aria-busy={busy}>
      <DialogHeader>
        <DialogTitle>
          {t('settingsPeople.rename.title', { name: person.username })}
        </DialogTitle>
        <DialogDescription>{t('settingsPeople.rename.note')}</DialogDescription>
      </DialogHeader>
      <FaultAlert {fault} />
      <Field
        label={t('settingsPeople.username')}
        error={usernameKey === undefined ? '' : t(usernameKey)}
        control={Input}
        controlProps={{
          value: username,
          type: 'text',
          autocomplete: 'off',
          oninput: (event: Event & { currentTarget: HTMLInputElement }) => {
            username = event.currentTarget.value;
          },
        }}
      />
      <Field
        label={t('settingsPeople.add.displayName')}
        description={t('settingsPeople.rename.displayNameNote')}
        error={displayKey === undefined ? '' : t(displayKey)}
        control={Input}
        controlProps={{
          value: displayName,
          type: 'text',
          autocomplete: 'off',
          oninput: (event: Event & { currentTarget: HTMLInputElement }) => {
            displayName = event.currentTarget.value;
          },
        }}
      />
      <DialogFooter>
        <DialogClose>
          {#snippet child({ props })}
            <Button {...props} variant="secondary">
              {t('primitives.cancel')}
            </Button>
          {/snippet}
        </DialogClose>
        <Button type="submit" disabled={blocked}>
          {t('settingsPeople.rename.confirm')}
        </Button>
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
