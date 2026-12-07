<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import { describeFault } from '../../i18n';
  import { usernameTaken } from './people.fixtures';
  import RenamePersonDialog from './rename-person-dialog.svelte';
  import type { PersonRow } from './types';

  const { Story } = defineMeta({
    title: 'Parts/Screen components/Settings People/Rename Person',
    component: RenamePersonDialog,
  });

  const person: PersonRow = {
    id: 'jana',
    username: 'jana@printfarm.example',
    displayName: 'Jana Dvořáková',
    role: 'admin',
    createdAt: '2026-02-14T08:05:00Z',
    isSelf: false,
    isLastAdmin: false,
  };

  const taken = ['operator@printfarm.example', 'workshop@printfarm.example'];
</script>

<Story
  name="Open"
  args={{
    person,
    taken,
    busy: false,
    onOpenChange: () => undefined,
    onRename: () => undefined,
  }}
/>

<Story
  name="A Rename Is In Flight"
  args={{
    person,
    taken,
    busy: true,
    onOpenChange: () => undefined,
    onRename: () => undefined,
  }}
/>

<Story
  name="The Core Refused The Name"
  args={{
    person,
    taken,
    busy: false,
    fault: describeFault(usernameTaken),
    onOpenChange: () => undefined,
    onRename: () => undefined,
  }}
/>
