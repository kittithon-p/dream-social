/**
 * Puts another address on the page that is open without asking the web server for the page again, so that what follows
 * the address, such as a tab, changes at once.
 *
 * Tabs depend on it. A tab is chosen whenever it gets the focus while it is not the open one, and the focus returns to it
 * when a dialog closes. While the address waited for the server, the tab was chosen a second time in this way, and that
 * took the place of the link the dialog had been about: the person agreed to leave, and nothing happened.
 */
export function showAddress(address: string): void {
  window.history.replaceState(null, '', address)
}
