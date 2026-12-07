## Context

Info currently lists one row for each (user, engine, user agent, HWID). Each row has its own delivered revision and last fetch time. A client upgrade can change its UA while retaining the same HWID. At most 32 observations per user and engine survive insertion of a new pair.

## Decisions

### Device cell

Replace the X-HWID column heading with Device. An unnamed device shows its selectable raw ID and a small "Add name" action. A named device shows the name as the primary text, a quieter monospace ID underneath, and an edit button with the accessible name "Edit device name". An empty HWID displays a dash. Use the same cell in the mobile layout. Keep Raw UA scoped to the User agent column.

The desktop example uses short sample IDs for readability.

| User agent | Device | Last fetch | |
| --- | --- | --- | --- |
| Clash Mi 1.4 · iOS | **Work phone** · Edit<br>`ios-ab12` | All v4 | Delete |
| Clash Mi 1.3 · iOS | **Work phone** · Edit<br>`ios-ab12` | All v3 (outdated) | Delete |
| Clash Mi · Android | `android-cd34` · Add name | All v4 | Delete |
| curl | — | All v4 | Delete |

Edit in place with one text input, Save and Cancel. Enter saves and Escape cancels the edit while keeping Info open. Show a failed save next to the input and retain the draft. After a successful save, update every occurrence of the HWID in the dialog. Keep one observation per pair so its revision, fetch time and Delete action stay unambiguous. Names are plain Unicode text, trimmed, with a proposed limit of 80 Unicode code points. Different IDs may share a name.

### Name ownership and lifetime

Use a separate table with primary key (user_id, hwid), a non-empty name and a foreign key to users with ON DELETE CASCADE. Store the exact non-empty HWID already normalized by the subscription handler. A name belongs to one subscription owner across that owner's UAs and engines. Client-supplied IDs can coincide across users. A changed HWID starts unnamed.

Join by owner and HWID on the authenticated Info read. Create a mapping only on an explicit admin save for an observed ID. Perform that existence check and write atomically. If the last observation disappears before a first save, refresh the list and explain why the save failed. Existing mappings remain editable by owner and ID even without observations. Saving a blank name or selecting Remove clears the mapping. Place Remove at the right edge below the input, with Save and Cancel on the left.

Deleting an observation, clearing all observations or evicting an old pair keeps saved names. A later fetch of the same ID picks up the name on the next Info read. Keep a collapsed "Saved names" section available below Clients even when the observation list is empty. Load the user's mappings in pages on expansion and allow editing or forgetting a mapping there. The bulk confirmation should explicitly say that saved device names are kept.

### Growth and alternatives

Public fetches perform zero writes to the names table. Renaming updates one row. Stored rows equal the distinct (user, HWID) pairs an administrator has named and has yet to forget. The proposal imposes no automatic expiry or numeric cap on this manually managed collection. Separating it from the 32-pair history lets the administrator clear fetch records without losing names. Forgetting a name deletes its row, and deleting the user removes all such rows. Opening Info should only join names for displayed observations; expanding Saved names reads the separate paged collection.

Storing a name on each observation would duplicate it across UA versions and erase it on eviction. A single global HWID directory would let a client-supplied identifier reveal another user's label. A fixed quota for names would require forgetting an intentionally saved device before naming another. The per-user mapping makes these choices independent of public traffic.
