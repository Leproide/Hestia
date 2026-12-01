/*
 * Hestia - shared lists for small groups (web UI)
 * Copyright (C) 2026 Leproide
 * Author: https://github.com/Leproide
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program. If not, see <https://www.gnu.org/licenses/>.
 *
 * SPDX-License-Identifier: GPL-3.0-or-later
 *
 * Plain JavaScript, no dependencies. Security notes:
 * - The session lives in an HttpOnly cookie: this code never sees the token.
 * - Every request carries "X-Hestia: 1" (CSRF protection, checked server-side).
 * - User data is only ever inserted with textContent / attributes, never as
 *   HTML; the only markup set via innerHTML is the constant icon set below.
 */
'use strict';

(() => {
  // ---------------------------------------------------------------- i18n --
  const STR = {
    en: {
      welcome: 'Welcome back', loginSub: 'Sign in to see the lists shared with you.',
      username: 'Username', password: 'Password', signIn: 'Sign in',
      showPw: 'Show password', hidePw: 'Hide password',
      accountsByAdmin: 'Accounts are created by the administrator.',
      hi: 'Hi {0}', myLists: 'My lists', users: 'Users', settings: 'Settings',
      search: 'Search lists', all: 'All · {0}', mine: 'Created by me', shared: 'Shared',
      newList: 'New list', noLists: 'No lists here yet.', onlyMe: 'Only me', from: 'From {0}',
      sharedWith: 'Shared with {0}', person: 'person', people: 'people',
      refresh: 'Refresh', favAdd: 'Add to favourites', favRemove: 'Remove from favourites',
      dragHint: 'Drag to reorder (or focus and use arrow keys)', reorderOnlyAll: 'Clear search and filters to reorder.',
      back: 'Back', edit: 'Edit', editList: 'Edit list', delete: 'Delete', deleteList: 'Delete list',
      deleteListQ: 'Delete "{0}"? This cannot be undone.', clearDone: 'Clear completed',
      visibleTo: 'Visible to {0} {1}', doneCount: '{0} of {1} done', completed: 'Completed · {0}',
      emptyList: 'The list is empty. Add the first item below.',
      checkbox: 'Checkbox', note: 'Note', addItem: 'Add item…', addNote: 'Write a note…', add: 'Add',
      noteBy: 'Note · {0}', editItem: 'Edit item', save: 'Save', cancel: 'Cancel',
      name: 'Name', color: 'Colour', visibility: 'Visible to',
      visibilityHint: 'Only the people you select can see and edit the list', selectAll: 'All',
      owner: 'Owner', you: '{0} (you)', shareDisabled: 'You are not allowed to share lists.',
      notOwner: 'Only the owner can change name and visibility.',
      admins: 'Admins', disabled: 'Disabled', newUser: 'New user', editUser: 'Edit user',
      roleAdmin: 'Admin', roleUser: 'User', roleOff: 'Disabled',
      permAll: 'all permissions', permCreateShare: 'creates and shares', permCreate: 'creates lists', permUse: 'uses shared lists',
      displayName: 'Display name', newPassword: 'New password', pwKeep: 'Leave empty to keep it',
      pwRules: 'At least 10 characters', generate: 'Generate', mustChange: 'Ask to change it at next sign-in',
      role: 'Role', permissions: 'Permissions',
      pActive: 'Account active', pActiveD: 'If disabled, the user cannot sign in',
      pCreate: 'Create lists', pCreateD: 'Can create new lists',
      pShare: 'Share lists', pShareD: 'Can choose who sees their lists',
      pDelete: "Delete others' lists", pDeleteD: 'Also lists they did not create, if visible to them',
      removeUser: 'Remove user', removeUserQ: 'Remove {0}? The lists they own will be deleted too.',
      lastLogin: 'Last sign-in: {0}', never: 'Never signed in',
      tempPw: 'Temporary password, share it securely:', copy: 'Copy', copied: 'Copied', ok: 'OK',
      account: 'Account', signedInAs: 'Signed in as {0}', changePw: 'Change password', signOut: 'Sign out',
      profile: 'Profile', avatarColor: 'Avatar colour', addPhoto: 'Add photo', changePhoto: 'Change photo',
      removePhoto: 'Remove photo', photoHint: 'Optional. Visible to the people you share lists with.',
      photoAfterCreate: 'Save the user first, then you can add a photo.',
      theme: 'Theme', themeSystem: 'System', themeLight: 'Light', themeDark: 'Dark',
      language: 'Language', langSystem: 'System',
      currentPw: 'Current password', repeatPw: 'Repeat new password', pwMismatch: 'Passwords do not match',
      mustChangeTitle: 'Choose a new password',
      mustChangeText: 'The administrator asked you to change your password before continuing.',
      pwChanged: 'Password changed', saved: 'Saved',
      cropTitle: 'Adjust photo', cropHint: 'Drag to move, scroll / pinch or use the slider to zoom.', usePhoto: 'Use photo',
      zoom: 'Zoom',
      eNetwork: 'Cannot reach the server', eCreds: 'Wrong username or password',
      eTooMany: 'Too many attempts, try again later', eGeneric: 'Error: {0}',
      ePwShort: 'Password too short (at least 10 characters)', eWrongPw: 'Current password is wrong',
      eTaken: 'Username already in use', eUsername: 'Username: 2-32 characters, a-z 0-9 . _ -',
      eLastAdmin: 'There must be at least one active administrator', eForbidden: 'You are not allowed to do this',
      eNotFound: 'Not found (maybe deleted)', eSession: 'Session expired, sign in again',
      ePwSame: 'The new password must be different', eText: 'Text is empty or too long',
      eName: 'Name is empty or too long', eSelf: 'You cannot do this on your own account',
      eLimit: 'Limit reached', eImage: 'Image not valid or too large',
      colors: {
        blue: 'Blue', orange: 'Orange', yellow: 'Yellow', green: 'Green', purple: 'Purple', red: 'Red',
        teal: 'Teal', gray: 'Gray', pink: 'Pink', brown: 'Brown', slate: 'Slate', amber: 'Amber',
      },
    },
    it: {
      welcome: 'Bentornato', loginSub: 'Accedi per vedere le liste condivise con te.',
      username: 'Nome utente', password: 'Password', signIn: 'Accedi',
      showPw: 'Mostra password', hidePw: 'Nascondi password',
      accountsByAdmin: "Gli account vengono creati dall'amministratore.",
      hi: 'Ciao {0}', myLists: 'Le mie liste', users: 'Utenti', settings: 'Impostazioni',
      search: 'Cerca liste', all: 'Tutte · {0}', mine: 'Create da me', shared: 'Condivise',
      newList: 'Nuova lista', noLists: 'Nessuna lista qui.', onlyMe: 'Solo io', from: 'Da {0}',
      sharedWith: 'Condivisa con {0}', person: 'persona', people: 'persone',
      refresh: 'Aggiorna', favAdd: 'Aggiungi ai preferiti', favRemove: 'Togli dai preferiti',
      dragHint: 'Trascina per riordinare (o seleziona e usa le frecce)', reorderOnlyAll: 'Togli ricerca e filtri per riordinare.',
      back: 'Indietro', edit: 'Modifica', editList: 'Modifica lista', delete: 'Elimina', deleteList: 'Elimina lista',
      deleteListQ: 'Eliminare "{0}"? L\'operazione non è reversibile.', clearDone: 'Rimuovi completati',
      visibleTo: 'Visibile a {0} {1}', doneCount: '{0} di {1} fatti', completed: 'Completati · {0}',
      emptyList: 'La lista è vuota. Aggiungi il primo elemento qui sotto.',
      checkbox: 'Checkbox', note: 'Nota', addItem: 'Aggiungi elemento…', addNote: 'Scrivi una nota…', add: 'Aggiungi',
      noteBy: 'Nota · {0}', editItem: 'Modifica elemento', save: 'Salva', cancel: 'Annulla',
      name: 'Nome', color: 'Colore', visibility: 'Visibile a',
      visibilityHint: 'Solo chi selezioni vede e modifica la lista', selectAll: 'Tutti',
      owner: 'Proprietario', you: '{0} (tu)', shareDisabled: 'Non hai il permesso di condividere liste.',
      notOwner: 'Solo il proprietario può cambiare nome e visibilità.',
      admins: 'Admin', disabled: 'Disattivati', newUser: 'Nuovo utente', editUser: 'Modifica utente',
      roleAdmin: 'Admin', roleUser: 'Utente', roleOff: 'Disattivato',
      permAll: 'tutti i permessi', permCreateShare: 'crea e condivide', permCreate: 'crea liste', permUse: 'usa liste condivise',
      displayName: 'Nome visualizzato', newPassword: 'Nuova password', pwKeep: 'Lascia vuoto per non cambiarla',
      pwRules: 'Almeno 10 caratteri', generate: 'Genera', mustChange: 'Chiedi di cambiarla al prossimo accesso',
      role: 'Ruolo', permissions: 'Permessi',
      pActive: 'Account attivo', pActiveD: 'Se disattivato non può accedere',
      pCreate: 'Crea liste', pCreateD: 'Può creare nuove liste',
      pShare: 'Condivide liste', pShareD: 'Può scegliere a chi rendere visibili le sue liste',
      pDelete: 'Elimina liste altrui', pDeleteD: 'Anche liste che non ha creato, se visibili',
      removeUser: 'Rimuovi utente', removeUserQ: 'Rimuovere {0}? Verranno eliminate anche le liste di sua proprietà.',
      lastLogin: 'Ultimo accesso: {0}', never: 'Mai entrato',
      tempPw: 'Password temporanea, comunicala in modo sicuro:', copy: 'Copia', copied: 'Copiato', ok: 'OK',
      account: 'Account', signedInAs: 'Connesso come {0}', changePw: 'Cambia password', signOut: 'Esci',
      profile: 'Profilo', avatarColor: 'Colore avatar', addPhoto: 'Aggiungi foto', changePhoto: 'Cambia foto',
      removePhoto: 'Rimuovi foto', photoHint: 'Facoltativa. La vedono le persone con cui condividi le liste.',
      photoAfterCreate: "Salva prima l'utente, poi potrai aggiungere la foto.",
      theme: 'Tema', themeSystem: 'Sistema', themeLight: 'Chiaro', themeDark: 'Scuro',
      language: 'Lingua', langSystem: 'Sistema',
      currentPw: 'Password attuale', repeatPw: 'Ripeti nuova password', pwMismatch: 'Le password non coincidono',
      mustChangeTitle: 'Scegli una nuova password',
      mustChangeText: "L'amministratore ti chiede di cambiare password prima di continuare.",
      pwChanged: 'Password cambiata', saved: 'Salvato',
      cropTitle: 'Sistema la foto', cropHint: 'Trascina per spostare, rotellina / pizzico o cursore per ingrandire.', usePhoto: 'Usa foto',
      zoom: 'Zoom',
      eNetwork: 'Server non raggiungibile', eCreds: 'Nome utente o password errati',
      eTooMany: 'Troppi tentativi, riprova più tardi', eGeneric: 'Errore: {0}',
      ePwShort: 'Password troppo corta (almeno 10 caratteri)', eWrongPw: 'La password attuale è errata',
      eTaken: 'Nome utente già in uso', eUsername: 'Nome utente: 2-32 caratteri, a-z 0-9 . _ -',
      eLastAdmin: 'Deve restare almeno un amministratore attivo', eForbidden: 'Non hai il permesso per questa operazione',
      eNotFound: 'Non trovato (forse eliminato)', eSession: 'Sessione scaduta, accedi di nuovo',
      ePwSame: 'La nuova password deve essere diversa', eText: 'Testo vuoto o troppo lungo',
      eName: 'Nome vuoto o troppo lungo', eSelf: 'Non puoi farlo sul tuo account',
      eLimit: 'Limite raggiunto', eImage: 'Immagine non valida o troppo grande',
      colors: {
        blue: 'Blu', orange: 'Arancio', yellow: 'Giallo', green: 'Verde', purple: 'Viola', red: 'Rosso',
        teal: 'Verde acqua', gray: 'Grigio', pink: 'Rosa', brown: 'Marrone', slate: 'Ardesia', amber: 'Ambra',
      },
    },
  };

  const store = {
    get(k) { try { return localStorage.getItem(k); } catch { return null; } },
    set(k, v) { try { localStorage.setItem(k, v); } catch { /* private mode */ } },
  };

  let lang = 'en';
  function pickLang() {
    const saved = store.get('hestia.lang') || '';
    lang = saved || ((navigator.language || 'en').toLowerCase().startsWith('it') ? 'it' : 'en');
    document.documentElement.lang = lang;
  }
  function t(key, ...args) {
    const s = (STR[lang] && STR[lang][key]) ?? STR.en[key] ?? key;
    return typeof s === 'string' ? s.replace(/\{(\d)\}/g, (_, i) => String(args[Number(i)] ?? '')) : s;
  }

  const ERRORS = {
    invalid_credentials: 'eCreds', too_many_attempts: 'eTooMany', password_too_short: 'ePwShort',
    wrong_password: 'eWrongPw', username_taken: 'eTaken', invalid_username: 'eUsername',
    last_admin: 'eLastAdmin', forbidden: 'eForbidden', not_owner: 'eForbidden', share_not_allowed: 'eForbidden',
    create_not_allowed: 'eForbidden', delete_not_allowed: 'eForbidden', not_found: 'eNotFound',
    password_unchanged: 'ePwSame', invalid_text: 'eText', invalid_name: 'eName', invalid_display_name: 'eName',
    cannot_disable_self: 'eSelf', cannot_delete_self: 'eSelf', too_many_users: 'eLimit',
    too_many_lists: 'eLimit', too_many_items: 'eLimit', storage_full: 'eLimit',
    invalid_image: 'eImage', jpeg_required: 'eImage', body_too_large: 'eImage',
  };
  const errorText = (code) => (ERRORS[code] ? t(ERRORS[code]) : t('eGeneric', code));

  // ------------------------------------------------------------- palette --
  const LIST_COLORS = {
    blue: '#3b5bdb', orange: '#e8590c', yellow: '#e67700', green: '#2f9e44',
    purple: '#7048e8', red: '#e03131', teal: '#0c8599', gray: '#495057',
  };
  const USER_COLORS = {
    blue: '#3b5bdb', orange: '#c2410c', green: '#2f7d4f', purple: '#7c3aed', red: '#b42318',
    teal: '#0f766e', pink: '#be185d', brown: '#8a4b08', slate: '#475569', amber: '#b45309',
  };
  function userColor(u) {
    if (u && USER_COLORS[u.color]) return USER_COLORS[u.color];
    const vals = Object.values(USER_COLORS);
    let h = 0;
    for (const ch of String(u && u.id)) h = (h * 31 + ch.charCodeAt(0)) | 0;
    return vals[Math.abs(h) % vals.length];
  }

  // --------------------------------------------------------------- icons --
  // Constant SVG paths (24x24, stroke). Never contains user data.
  const ICONS = {
    lists: '<path d="M9 6h11M9 12h11M9 18h11"/><circle cx="4.5" cy="6" r="1"/><circle cx="4.5" cy="12" r="1"/><circle cx="4.5" cy="18" r="1"/>',
    users: '<circle cx="9" cy="8" r="3.5"/><path d="M2.5 20c.8-3.5 3.4-5.5 6.5-5.5s5.7 2 6.5 5.5M16 4.5a3.5 3.5 0 0 1 0 7M18.5 14.8c1.6.8 2.6 2.5 3 5.2"/>',
    settings: '<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M2 12h3M19 12h3M4.9 19.1L7 17M17 7l2.1-2.1"/>',
    add: '<path d="M12 5v14M5 12h14"/>',
    back: '<path d="M15 5l-7 7 7 7"/>',
    close: '<path d="M6 6l12 12M18 6L6 18"/>',
    edit: '<path d="M4 20h4L19 9l-4-4L4 16v4zM13.5 6.5l4 4"/>',
    delete: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
    refresh: '<path d="M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7"/>',
    star: '<path d="M12 3.5l2.6 5.3 5.9.9-4.25 4.15 1 5.85L12 16.9l-5.25 2.8 1-5.85L3.5 9.7l5.9-.9z"/>',
    starFilled: '<path fill="currentColor" d="M12 3.5l2.6 5.3 5.9.9-4.25 4.15 1 5.85L12 16.9l-5.25 2.8 1-5.85L3.5 9.7l5.9-.9z"/>',
    note: '<path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9zM14 3v6h6M8 13h8M8 17h5"/>',
    check: '<path d="M5 12l5 5 9-10"/>',
    lock: '<path d="M7 11V7a5 5 0 0 1 10 0v4M5 11h14v10H5z"/>',
    eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
    logout: '<path d="M15 4h4v16h-4M10 8l-4 4 4 4M6 12h10"/>',
    grip: '<circle cx="9" cy="6" r="1.2"/><circle cx="15" cy="6" r="1.2"/><circle cx="9" cy="12" r="1.2"/><circle cx="15" cy="12" r="1.2"/><circle cx="9" cy="18" r="1.2"/><circle cx="15" cy="18" r="1.2"/>',
    sweep: '<path d="M4 7h10M4 12h7M4 17h5M15 13l5 5M20 13l-5 5"/>',
    userAdd: '<circle cx="10" cy="8" r="3.5"/><path d="M3.5 20c.8-3.5 3.4-5.5 6.5-5.5 1.3 0 2.5.3 3.5.9M18 14v6M15 17h6"/>',
  };
  // Strings for MFA, sessions/devices, pairing and the System page.
  Object.assign(STR.en, {
    mfaTitle: 'Two-factor authentication', mfaCodeLabel: 'Code from the authenticator app or a recovery code',
    mfaLoginText: 'Enter the 6-digit code shown by your authenticator app.', verify: 'Verify',
    useRecovery: 'Lost the phone? Type one of your recovery codes instead.',
    security: 'Security', mfaOn: 'Two-factor authentication is on', mfaOff: 'Two-factor authentication is off',
    mfaEnable: 'Set up two-factor authentication', mfaDisable: 'Turn off', mfaRegen: 'New recovery codes',
    recoveryLeft: '{0} recovery codes left', mfaScan: '1. Scan the QR code with an authenticator app (Aegis, 2FAS, Google or Microsoft Authenticator…).',
    mfaManual: 'Or enter this key manually (time-based, 6 digits):', mfaEnter: '2. Type the code the app shows:',
    mfaRequiredText: 'Your administrator requires two-factor authentication. Set it up to continue.',
    recoveryTitle: 'Recovery codes', recoveryText: 'Each code works once if you lose the phone. Save them now: they are not shown again.',
    download: 'Download', confirmTitle: 'Confirm it is you', currentPwShort: 'Password', codeShort: '2FA code (or recovery code)',
    sessions: 'Sessions and devices', webSessions: 'Browsers', devicesT: 'Paired apps', thisBrowser: 'this browser', thisDevice: 'this device',
    lastSeen: 'Last seen {0}', revoke: 'Revoke', signOutOthers: 'Sign out other browsers', rename: 'Rename', noDevices: 'No app paired yet.', noSessions: 'Not signed in on any browser.',
    pairDevice: 'Pair an app', pairTitle: 'Pair the Android app', pairText: 'In the app choose "Scan QR code", or "Enter manually" with the server and code below.',
    pairServer: 'Server', pairCode: 'Code', pairExpires: 'Valid once, for {0}', pairExpired: 'The code has expired.', pairDone: 'Done',
    pairHow: 'How do you want to pair?', pairQrOpt: 'QR code (10 min)', pairLinkOpt: 'Link {0} h',
    pairQrHint: 'Scan it now with the app from another screen.',
    pairLinkHint: 'A link that opens the app with server and code filled in: useful on this same phone, or to send to yourself. Valid once; until it is used or expires, whoever has it can pair a phone to your account.',
    pairNext: 'Continue', pairLinkTitle: 'Pairing link', pairLinkText: 'Open it on the phone with the Hestia app installed. It works once.',
    pairLinkUntil: 'Valid until {0}', share: 'Share', pairedBy: 'by {0}', conflictTitle: 'Changed meanwhile', conflictText: 'Someone changed this item while you were editing it. Your text was not saved: choose how to go on.', conflictCurrent: 'Current version', conflictMine: 'Your version', conflictKeep: 'Keep current', conflictEdit: 'Edit mine', conflictUseMine: 'Save mine', invites: 'Pending pairing codes', inviteQr: 'QR code', inviteLink: 'Link',
    inviteUntil: 'until {0}', cancelInvite: 'Cancel', pairFor: 'Pair an app for {0}',
    pairLinkHintFor: 'A link that opens the app with server and code filled in, to send to {0}. Valid once; until it is used or expires, whoever has it can pair a phone to {0}\'s account.',
    deviceName: 'Device name', system: 'System', serverSettings: 'Server settings',
    publicUrl: 'Public address (https://…)', publicUrlHint: 'Used in the pairing QR codes.',
    repoUrl: 'Release repository (optional)', repoUrlHint: 'e.g. https://github.com/Leproide/Hestia. Empty = no automatic check: update by uploading a package.',
    mfaAll: 'Require two-factor authentication for everyone', mfaAllHint: 'Users without it must set it up at their next sign-in.',
    updates: 'Updates', installed: 'Installed', available: 'Latest release', checkNow: 'Check now', installUpdate: 'Install {0}',
    upToDate: 'Up to date', notChecked: 'Not checked yet', uploadPkg: 'Upload a package (.zip)', installUploaded: 'Install uploaded {0}',
    updKeys: 'Trusted update key', noKey: 'No update key installed (/etc/hestia/update.pub): updates are disabled.',
    noHelper: 'The update helper is not installed (run the installer with --repair).',
    statusLabel: 'Status', log: 'Log', backup: 'Backup and migration',
    exportText: 'Exports users, lists, photos, settings, second factors and paired apps into one encrypted file. Keep the password: without it the file cannot be opened.',
    archivePw: 'Archive password (at least 12 characters)', archivePw2: 'Repeat archive password', exportBtn: 'Export',
    importText: 'Replaces ALL data of this server with an exported archive. A backup of the current data is taken first and restored automatically if anything fails.',
    importBtn: 'Import', archiveFile: 'Archive file (.hbk)', importQ: 'Replace all data with this archive?',
    working: 'Working…', updDone: 'Completed', updFailed: 'Failed', updRolled: 'Failed: previous state restored',
    reloadSoon: 'The service is restarting; this page reloads when it is back.', mfaReqUser: 'Require two-factor authentication',
    resetMfa: 'Reset second factor', resetMfaQ: 'Remove the second factor of {0}? They will be signed out.',
    mfaBadge: '2FA', schema: 'Data schema {0}', saveSettings: 'Save settings',
    eCode: 'Wrong code', eTicket: 'Sign-in expired, enter the password again', eBusy: 'Another operation is in progress',
    eNoKey: 'No trusted update key on the server', eSig: 'Package signature not valid', eArchivePw: 'Wrong archive password',
    eArchiveBad: 'The archive is damaged or not a Hestia backup', eArchiveNew: 'The archive comes from a newer version: update this server first',
    eArchiveShort: 'Archive password too short (at least 12 characters)', ePublicUrl: 'Public address must be https://host',
    eRepoUrl: 'Repository must be https://host/owner/repo', eOwnMfa: 'Turn on your own two-factor authentication first',
    eMfaRequired: 'Two-factor authentication is required for your account', eNotNewer: 'This package is not newer than the installed version',
    ePublicMissing: 'Set the public address in System first', eTooManyCodes: 'Too many pending codes, wait a few minutes',
    eHelper: 'Update helper missing on the server', eWebOnly: 'Only available from the web UI',
    eUploadChanged: 'The uploaded package changed: check the version and confirm again',
    ePwChangedMeanwhile: 'The password was changed meanwhile (for example by an administrator): sign in again',
  });
  Object.assign(STR.it, {
    mfaTitle: 'Verifica in due passaggi', mfaCodeLabel: "Codice dell'app di autenticazione o codice di recupero",
    mfaLoginText: "Inserisci il codice a 6 cifre mostrato dall'app di autenticazione.", verify: 'Verifica',
    useRecovery: 'Hai perso il telefono? Scrivi uno dei codici di recupero.',
    security: 'Sicurezza', mfaOn: 'Verifica in due passaggi attiva', mfaOff: 'Verifica in due passaggi non attiva',
    mfaEnable: 'Attiva la verifica in due passaggi', mfaDisable: 'Disattiva', mfaRegen: 'Nuovi codici di recupero',
    recoveryLeft: '{0} codici di recupero rimasti', mfaScan: "1. Inquadra il QR code con un'app di autenticazione (Aegis, 2FAS, Google o Microsoft Authenticator…).",
    mfaManual: 'Oppure inserisci questa chiave a mano (basata sul tempo, 6 cifre):', mfaEnter: "2. Scrivi il codice mostrato dall'app:",
    mfaRequiredText: "L'amministratore richiede la verifica in due passaggi. Attivala per continuare.",
    recoveryTitle: 'Codici di recupero', recoveryText: 'Ogni codice funziona una volta se perdi il telefono. Salvali adesso: non verranno più mostrati.',
    download: 'Scarica', confirmTitle: 'Conferma la tua identità', currentPwShort: 'Password', codeShort: 'Codice 2FA (o di recupero)',
    sessions: 'Sessioni e dispositivi', webSessions: 'Browser', devicesT: 'App associate', thisBrowser: 'questo browser', thisDevice: 'questo dispositivo',
    lastSeen: 'Ultimo accesso {0}', revoke: 'Revoca', signOutOthers: 'Esci dagli altri browser', rename: 'Rinomina', noDevices: 'Nessuna app associata.', noSessions: 'Nessun accesso da browser.',
    pairDevice: "Associa un'app", pairTitle: "Associa l'app Android", pairText: 'Nell\'app scegli "Scansiona QR code", oppure "Inserisci manualmente" con server e codice qui sotto.',
    pairServer: 'Server', pairCode: 'Codice', pairExpires: 'Valido una volta, per {0}', pairExpired: 'Il codice è scaduto.', pairDone: 'Fatto',
    pairHow: 'Come vuoi associare l\'app?', pairQrOpt: 'QR code (10 min)', pairLinkOpt: 'Link {0} ore',
    pairQrHint: 'Da inquadrare subito con l\'app, da un altro schermo.',
    pairLinkHint: 'Un link che apre l\'app con server e codice già compilati: utile su questo stesso telefono o da mandare a te stesso. Vale una volta; finché non viene usato o non scade, chi lo ha può associare un telefono al tuo account.',
    pairNext: 'Continua', pairLinkTitle: 'Link di associazione', pairLinkText: 'Aprilo sul telefono con l\'app Hestia installata. Funziona una volta sola.',
    pairLinkUntil: 'Valido fino al {0}', share: 'Condividi', pairedBy: 'da {0}', conflictTitle: 'Modificata nel frattempo', conflictText: 'Qualcuno ha modificato questa voce mentre la stavi modificando. Il tuo testo non è stato salvato: scegli come proseguire.', conflictCurrent: 'Versione attuale', conflictMine: 'La tua versione', conflictKeep: 'Tieni l\'attuale', conflictEdit: 'Modifica la mia', conflictUseMine: 'Salva la mia', invites: 'Codici di associazione in sospeso', inviteQr: 'QR code', inviteLink: 'Link',
    inviteUntil: 'fino al {0}', cancelInvite: 'Annulla', pairFor: 'Associa un\'app per {0}',
    pairLinkHintFor: 'Un link che apre l\'app con server e codice già compilati, da mandare a {0}. Vale una volta; finché non viene usato o non scade, chi lo ha può associare un telefono all\'account di {0}.',
    deviceName: 'Nome dispositivo', system: 'Sistema', serverSettings: 'Impostazioni del server',
    publicUrl: 'Indirizzo pubblico (https://…)', publicUrlHint: 'Usato nei QR code di associazione.',
    repoUrl: 'Repository dei rilasci (facoltativo)', repoUrlHint: 'Es. https://github.com/Leproide/Hestia. Vuoto = nessun controllo automatico: aggiorni caricando un pacchetto.',
    mfaAll: 'Richiedi la verifica in due passaggi a tutti', mfaAllHint: 'Chi non ce l\'ha dovrà attivarla al prossimo accesso.',
    updates: 'Aggiornamenti', installed: 'Installata', available: 'Ultimo rilascio', checkNow: 'Controlla ora', installUpdate: 'Installa {0}',
    upToDate: 'Aggiornato', notChecked: 'Non ancora controllato', uploadPkg: 'Carica un pacchetto (.zip)', installUploaded: 'Installa {0} caricato',
    updKeys: 'Chiave di aggiornamento fidata', noKey: 'Nessuna chiave di aggiornamento (/etc/hestia/update.pub): aggiornamenti disattivati.',
    noHelper: "L'helper di aggiornamento non è installato (esegui l'installer con --repair).",
    statusLabel: 'Stato', log: 'Log', backup: 'Backup e migrazione',
    exportText: 'Esporta utenti, liste, foto, impostazioni, secondi fattori e app associate in un unico file cifrato. Conserva la password: senza non si può aprire.',
    archivePw: "Password dell'archivio (almeno 12 caratteri)", archivePw2: "Ripeti la password dell'archivio", exportBtn: 'Esporta',
    importText: 'Sostituisce TUTTI i dati di questo server con un archivio esportato. Prima viene fatto un backup dei dati attuali, ripristinato in automatico se qualcosa va storto.',
    importBtn: 'Importa', archiveFile: 'File di archivio (.hbk)', importQ: 'Sostituire tutti i dati con questo archivio?',
    working: 'In corso…', updDone: 'Completato', updFailed: 'Non riuscito', updRolled: 'Non riuscito: stato precedente ripristinato',
    reloadSoon: 'Il servizio si sta riavviando; la pagina si ricarica quando torna disponibile.', mfaReqUser: 'Richiedi la verifica in due passaggi',
    resetMfa: 'Azzera secondo fattore', resetMfaQ: 'Rimuovere il secondo fattore di {0}? Verrà disconnesso.',
    mfaBadge: '2FA', schema: 'Schema dati {0}', saveSettings: 'Salva impostazioni',
    eCode: 'Codice errato', eTicket: 'Accesso scaduto, reinserisci la password', eBusy: "C'è già un'operazione in corso",
    eNoKey: 'Nessuna chiave di aggiornamento fidata sul server', eSig: 'Firma del pacchetto non valida', eArchivePw: "Password dell'archivio errata",
    eArchiveBad: "L'archivio è danneggiato o non è un backup di Hestia", eArchiveNew: "L'archivio viene da una versione più recente: aggiorna prima questo server",
    eArchiveShort: "Password dell'archivio troppo corta (almeno 12 caratteri)", ePublicUrl: "L'indirizzo pubblico deve essere https://host",
    eRepoUrl: 'Il repository deve essere https://host/proprietario/repo', eOwnMfa: 'Attiva prima la tua verifica in due passaggi',
    eMfaRequired: 'Per il tuo account la verifica in due passaggi è obbligatoria', eNotNewer: 'Questo pacchetto non è più recente della versione installata',
    ePublicMissing: "Imposta prima l'indirizzo pubblico in Sistema", eTooManyCodes: 'Troppi codici in attesa, riprova tra qualche minuto',
    eHelper: "Manca l'helper di aggiornamento sul server", eWebOnly: "Disponibile solo dall'interfaccia web",
    eUploadChanged: 'Il pacchetto caricato è cambiato: controlla la versione e conferma di nuovo',
    ePwChangedMeanwhile: 'La password è stata cambiata nel frattempo (ad esempio da un amministratore): accedi di nuovo',
  });
  Object.assign(ERRORS, {
    invalid_code: 'eCode', login_expired: 'eTicket', busy: 'eBusy', no_update_key: 'eNoKey', bad_signature: 'eSig',
    archive_password: 'eArchivePw', archive_damaged: 'eArchiveBad', archive_newer: 'eArchiveNew', archive_password_short: 'eArchiveShort',
    invalid_public_url: 'ePublicUrl', invalid_repo_url: 'eRepoUrl', enable_own_mfa_first: 'eOwnMfa', mfa_required: 'eMfaRequired',
    not_newer: 'eNotNewer', public_url_missing: 'ePublicMissing', too_many_pairing_codes: 'eTooManyCodes', helper_missing: 'eHelper',
    web_only: 'eWebOnly', mfa_already_enabled: 'eGeneric', upload_changed: 'eUploadChanged',
    password_changed_meanwhile: 'ePwChangedMeanwhile', cannot_reset_self: 'eSelf',
  });
  Object.assign(ICONS, {
    shield: '<path d="M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z"/><path d="M9 12l2 2 4-4"/>',
    server: '<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01"/>',
    phone: '<rect x="7" y="2" width="10" height="20" rx="2"/><path d="M11 18h2"/>',
    globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>',
    download: '<path d="M12 4v11M7 10l5 5 5-5M5 20h14"/>',
    upload: '<path d="M12 20V9M7 14l5-5 5 5M5 4h14"/>',
    qr: '<path d="M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h2v2h-2zM18 18h2v2h-2zM14 18h2"/>',
    link: '<path d="M10 14a4 4 0 0 0 5.66 0l3-3a4 4 0 0 0-5.66-5.66l-1 1"/><path d="M14 10a4 4 0 0 0-5.66 0l-3 3a4 4 0 0 0 5.66 5.66l1-1"/>',
  });

  function icon(name) {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '2');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    svg.setAttribute('aria-hidden', 'true');
    svg.classList.add('i');
    svg.innerHTML = ICONS[name]; // constant markup only
    return svg;
  }

  // ----------------------------------------------------------------- DOM --
  /** el('div', {class, text, onclick, ...attrs}, ...children) */
  function el(tag, attrs, ...kids) {
    const n = document.createElement(tag);
    if (attrs) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v === null || v === undefined || v === false) continue;
        if (k === 'text') n.textContent = v;
        else if (k === 'class') n.className = v;
        else if (k.startsWith('on') && typeof v === 'function') n.addEventListener(k.slice(2), v);
        else if (k === 'value') n.value = v;
        else if (k === 'checked') n.checked = !!v;
        else if (k === 'style' && typeof v === 'object') {
          for (const [sk, sv] of Object.entries(v)) {
            if (sk.startsWith('--')) n.style.setProperty(sk, sv); else n.style[sk] = sv;
          }
        }
        else n.setAttribute(k, v === true ? '' : String(v));
      }
    }
    for (const kid of kids.flat()) {
      if (kid === null || kid === undefined || kid === false) continue;
      n.append(kid instanceof Node ? kid : document.createTextNode(String(kid)));
    }
    return n;
  }
  const $app = () => document.getElementById('app');
  function iconBtn(name, label, onclick, extra = '') {
    return el('button', { type: 'button', class: `icon-btn ${extra}`, 'aria-label': label, title: label, onclick }, icon(name));
  }

  let toastTimer = 0;
  function toast(msg) {
    const n = document.getElementById('toast');
    n.textContent = msg;
    n.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { n.hidden = true; }, 3500);
  }

  function avatar(u, size = 36) {
    const a = el('span', { class: 'avatar', style: { width: `${size}px`, height: `${size}px`, fontSize: `${Math.round(size * 0.4)}px`, background: userColor(u) } },
      (u.displayName || '?').trim().charAt(0).toUpperCase() || '?');
    if (u.avatarVersion > 0) {
      const img = el('img', { alt: '', src: `/api/users/${encodeURIComponent(u.id)}/avatar?v=${u.avatarVersion}`, loading: 'lazy' });
      img.addEventListener('error', () => img.remove());
      a.textContent = '';
      a.append(img);
    }
    a.title = u.displayName || '';
    return a;
  }
  function avatarStack(people, size = 22, max = 4) {
    return el('span', { class: 'avatars' }, people.slice(0, max).map((p) => avatar(p, size)));
  }

  function fmtDate(iso) {
    try { return new Intl.DateTimeFormat(lang, { dateStyle: 'short', timeStyle: 'short' }).format(new Date(iso)); }
    catch { return iso; }
  }

  // ----------------------------------------------------------------- API --
  class ApiError extends Error {
    constructor(code, status, body = null) { super(code); this.code = code; this.status = status; this.body = body; }
  }

  /** JSON API call. body: object (JSON) or Blob (sent as image/jpeg). */
  async function api(method, path, body) {
    const opts = { method, credentials: 'same-origin', headers: { 'X-Hestia': '1', Accept: 'application/json' } };
    if (body instanceof Blob) {
      opts.headers['Content-Type'] = body.type || 'application/octet-stream';
      opts.body = body;
    } else if (body !== undefined || method === 'POST' || method === 'PUT') {
      opts.headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(body ?? {});
    }
    let res;
    try { res = await fetch(path, opts); } catch { throw new ApiError('network', 0); }
    const text = await res.text();
    if (!res.ok) {
      let code = `http_${res.status}`;
      let body = null;
      try { body = JSON.parse(text); code = body.error || code; } catch { /* not JSON */ }
      throw new ApiError(code, res.status, body);
    }
    return { data: text ? JSON.parse(text) : null, text };
  }

  /** Runs fn; on error shows a message or handles session problems. */
  async function guard(fn) {
    try {
      return await fn();
    } catch (e) {
      if (e instanceof StaleError) return undefined; // answer for a previous session/view
      if (!(e instanceof ApiError)) { console.error(e); toast(t('eGeneric', e.message)); return undefined; }
      if (e.code === 'unauthorized') { if (S.me) toast(t('eSession')); endSession(); go('#/login'); }
      else if (e.code === 'password_change_required') { if (S.me) S.me.mustChangePassword = true; go('#/password'); }
      else if (e.code === 'mfa_setup_required') { if (S.me) S.me.mfaSetupRequired = true; go('#/mfa'); }
      else if (e.code === 'network') toast(t('eNetwork'));
      else toast(errorText(e.code));
      return undefined;
    }
  }

  // --------------------------------------------------------------- state --
  const S = {
    me: null,
    lists: [], listsText: '',
    detail: null, detailText: '',
    users: [], usersText: '',
    directory: [],
    filter: 'all', query: '',
    dragging: false,
    gen: 0, // bumped at every sign-in/sign-out: older answers are dropped
  };
  let view = null; // { update(): Promise } for live refresh

  /** Thrown when an answer belongs to a previous session or view. */
  class StaleError extends Error {}

  /** Forgets everything that belonged to the previous account. */
  function resetState() {
    S.gen++;
    S.lists = []; S.listsText = '';
    S.detail = null; S.detailText = '';
    S.users = []; S.usersText = '';
    S.directory = [];
    S.filter = 'all'; S.query = '';
    S.dragging = false;
    view = null;
  }
  function startSession(user) { resetState(); S.me = user; }
  function endSession() { resetState(); S.me = null; }

  async function fetchFresh(path) {
    const gen = S.gen;
    const r = await api('GET', path);
    if (gen !== S.gen) throw new StaleError();
    return r;
  }
  async function loadMe() {
    const r = await fetchFresh('/api/me');
    S.me = r.data;
    return S.me;
  }
  async function loadLists() {
    const r = await fetchFresh('/api/lists');
    const changed = r.text !== S.listsText;
    S.lists = r.data; S.listsText = r.text;
    return changed;
  }
  async function loadDetail(id) {
    const r = await fetchFresh(`/api/lists/${encodeURIComponent(id)}`);
    // The user may have opened another list meanwhile.
    if (!location.hash.startsWith(`#/list/${id}`)) throw new StaleError();
    const changed = r.text !== S.detailText || !S.detail || S.detail.id !== id;
    S.detail = r.data; S.detailText = r.text;
    return changed;
  }
  async function loadUsers() {
    const r = await fetchFresh('/api/admin/users');
    const changed = r.text !== S.usersText;
    S.users = r.data; S.usersText = r.text;
    return changed;
  }

  // -------------------------------------------------------------- theme --
  const mql = window.matchMedia('(prefers-color-scheme: dark)');
  function applyTheme() {
    const pref = store.get('hestia.theme') || 'system';
    const dark = pref === 'dark' || (pref === 'system' && mql.matches);
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  }
  mql.addEventListener('change', applyTheme);

  // ------------------------------------------------------------- router --
  function go(hash) {
    if (location.hash === hash) route(); else location.hash = hash;
  }
  window.addEventListener('hashchange', () => route());

  async function route() {
    closeDialogs();
    const h = location.hash || '#/lists';
    const parts = h.replace(/^#\/?/, '').split('/');
    if (!S.me && parts[0] !== 'login') {
      const ok = await (async () => { try { await loadMe(); return true; } catch (e) { return e; } })();
      if (ok !== true) {
        if (ok instanceof ApiError && ok.code === 'password_change_required') { S.me = { pending: true }; }
        else if (ok instanceof ApiError && ok.code === 'mfa_setup_required') { S.me = { mfaSetupRequired: true }; }
        else { renderLogin(); return; }
      }
    }
    if (S.me && (S.me.pending || S.me.mustChangePassword) && parts[0] !== 'password' && parts[0] !== 'login') {
      go('#/password');
      return;
    }
    if (S.me && S.me.mfaSetupRequired && !S.me.mustChangePassword && parts[0] !== 'mfa' && parts[0] !== 'login') {
      go('#/mfa');
      return;
    }
    switch (parts[0]) {
      case 'login': renderLogin(); break;
      case 'password': renderPassword(); break;
      case 'list':
        if (parts[2] === 'edit') renderListEditor(parts[1]);
        else renderDetail(parts[1]);
        break;
      case 'new': renderListEditor(null); break;
      case 'users': S.me.isAdmin ? renderUsers() : go('#/lists'); break;
      case 'user': S.me.isAdmin ? renderUserEditor(parts[1] === 'new' ? null : parts[1]) : go('#/lists'); break;
      case 'settings': renderSettings(); break;
      case 'mfa': renderMfaRequired(); break;
      case 'system': S.me.isAdmin ? renderSystem() : go('#/lists'); break;
      default: renderLists();
    }
  }

  function shell(active, ...content) {
    const nav = el('nav', { class: 'nav', 'aria-label': 'Main' },
      el('div', { class: 'brand' }, el('img', { class: 'logo-img', src: '/assets/icon-192.png', alt: '', width: '34', height: '34' }), 'Hestia'),
      navLink('#/lists', 'lists', t('myLists'), active === 'lists'),
      S.me && S.me.isAdmin ? navLink('#/users', 'users', t('users'), active === 'users') : null,
      S.me && S.me.isAdmin ? navLink('#/system', 'server', t('system'), active === 'system') : null,
      navLink('#/settings', 'settings', t('settings'), active === 'settings'),
      el('div', { class: 'spacer' }));
    const main = el('main', { class: 'main' }, el('div', { class: 'page' }, content));
    const root = $app();
    root.replaceChildren(el('div', { class: 'shell' }, nav, main));
    window.scrollTo(0, 0);
  }
  function navLink(href, ic, label, current) {
    return el('a', { href, 'aria-current': current ? 'page' : null }, icon(ic), el('span', { text: label }));
  }

  // -------------------------------------------------------------- login --
  function renderLogin() {
    view = null;
    const user = el('input', { type: 'text', id: 'u', autocomplete: 'username', required: true, autocapitalize: 'none', spellcheck: 'false', value: store.get('hestia.user') || '' });
    const pw = passwordInput('p', 'current-password');
    const btn = el('button', { class: 'btn block', type: 'submit', text: t('signIn') });
    const form = el('form', {
      onsubmit: async (e) => {
        e.preventDefault();
        btn.disabled = true;
        await guard(async () => {
          const r = await api('POST', '/api/login', { username: user.value.trim(), password: pw.input.value, web: true });
          store.set('hestia.user', user.value.trim().toLowerCase());
          if (r.data.mfaRequired) { renderLoginMfa(r.data.ticket); return; }
          startSession(r.data.user);
          store.set('hestia.user', S.me.username);
          go(S.me.mustChangePassword ? '#/password' : '#/lists');
        });
        pw.input.value = '';
        btn.disabled = false;
      },
    },
    el('img', { class: 'logo-img', src: '/assets/icon-192.png', alt: 'Hestia', width: '72', height: '72' }),
    el('div', { class: 'stack' }, el('h1', { text: t('welcome') }), el('p', { class: 'muted', style: { margin: 0 }, text: t('loginSub') })),
    el('label', { class: 'field', for: 'u' }, t('username'), user),
    el('label', { class: 'field', for: 'p' }, t('password'), pw.wrap),
    btn,
    el('p', { class: 'muted small', style: { margin: 0 }, text: t('accountsByAdmin') }));
    $app().replaceChildren(el('div', { class: 'login' }, form));
    (user.value ? pw.input : user).focus();
  }

  function passwordInput(id, autocomplete, placeholder) {
    const input = el('input', { type: 'password', id, autocomplete, placeholder, spellcheck: 'false' });
    const toggle = iconBtn('eye', t('showPw'), () => {
      const show = input.type === 'password';
      input.type = show ? 'text' : 'password';
      toggle.setAttribute('aria-label', show ? t('hidePw') : t('showPw'));
    });
    return { input, wrap: el('div', { class: 'pw-wrap' }, input, toggle) };
  }

  // ------------------------------------------------------------- lists --
  function renderLists() {
    const listBox = el('div', { class: 'stack', id: 'lists' });
    const refreshBtn = iconBtn('refresh', t('refresh'), async () => {
      refreshBtn.classList.add('spin');
      const start = Date.now();
      await guard(async () => { await loadLists(); paint(); });
      setTimeout(() => refreshBtn.classList.remove('spin'), Math.max(0, 600 - (Date.now() - start)));
    });
    const search = el('input', { type: 'search', placeholder: t('search'), 'aria-label': t('search'), value: S.query,
      oninput: () => { S.query = search.value; paint(); } });
    const chips = el('div', { class: 'chips', role: 'group' });
    const canCreate = S.me.canCreate || S.me.isAdmin;

    function paintChips() {
      chips.replaceChildren(
        chip(t('all', S.lists.length), S.filter === 'all', () => { S.filter = 'all'; paint(); }),
        chip(t('mine'), S.filter === 'mine', () => { S.filter = 'mine'; paint(); }),
        chip(t('shared'), S.filter === 'shared', () => { S.filter = 'shared'; paint(); }));
    }
    function paint() {
      if (S.dragging) return;
      paintChips();
      const q = S.query.trim().toLowerCase();
      const shown = S.lists.filter((l) => {
        const f = S.filter === 'all' || (S.filter === 'mine' ? l.owner.id === S.me.id : l.owner.id !== S.me.id);
        return f && (!q || l.name.toLowerCase().includes(q));
      });
      const canReorder = S.filter === 'all' && !q;
      if (!shown.length) { listBox.replaceChildren(el('p', { class: 'empty', text: t('noLists') })); return; }
      listBox.replaceChildren(...shown.map((l) => listCard(l, canReorder)));
      if (canReorder) {
        sortable(listBox, (ids) => guard(async () => {
          const byId = Object.fromEntries(S.lists.map((l) => [l.id, l]));
          S.lists = ids.map((id) => byId[id]).filter(Boolean);
          await api('POST', '/api/me/list-order', { listIds: ids });
          await loadLists(); paint();
        }));
      }
    }

    shell('lists',
      el('div', { class: 'page-head' },
        el('div', { class: 'title' }, el('span', { class: 'muted', text: t('hi', S.me.displayName) }), el('h1', { text: t('myLists') })),
        el('div', { class: 'row' }, refreshBtn,
          canCreate ? el('a', { class: 'btn', href: '#/new' }, icon('add'), t('newList')) : null)),
      search, chips, listBox);

    view = { update: async () => { if (await loadLists()) paint(); } };
    paint();
    guard(async () => { await loadLists(); paint(); });
  }

  function chip(label, pressed, onclick) {
    return el('button', { type: 'button', class: 'chip', 'aria-pressed': String(pressed), onclick, text: label });
  }

  function listCard(l, canReorder) {
    const people = [l.owner, ...l.visibleTo];
    const n = l.visibleTo.length;
    const meta = n === 0 && l.owner.id === S.me.id ? t('onlyMe')
      : l.owner.id !== S.me.id ? t('from', l.owner.displayName)
      : t('sharedWith', `${n} ${n === 1 ? t('person') : t('people')}`);
    const pct = l.total ? Math.round((l.done / l.total) * 100) : 0;
    const star = iconBtn(l.favorite ? 'starFilled' : 'star', l.favorite ? t('favRemove') : t('favAdd'), (e) => {
      e.stopPropagation();
      guard(async () => {
        await api('PUT', `/api/lists/${encodeURIComponent(l.id)}/favorite`, { favorite: !l.favorite });
        S.listsText = '';
        if (view && view.update) await view.update();
      });
    }, l.favorite ? 'star-on' : '');
    const card = el('div', {
      class: 'list-card', role: 'link', tabindex: '0', 'data-id': l.id, 'data-group': l.favorite ? '0' : '1',
      onclick: () => go(`#/list/${l.id}`),
      onkeydown: (e) => { if (e.key === 'Enter' && e.target === card) go(`#/list/${l.id}`); },
    },
    el('span', { class: 'badge', style: { background: LIST_COLORS[l.color] || LIST_COLORS.blue }, text: l.name.trim().charAt(0).toUpperCase() }),
    el('div', { class: 'body' },
      el('div', { class: 'row' }, el('span', { class: 'name grow', text: l.name }),
        l.total ? el('span', { class: 'muted small', text: `${l.done}/${l.total}` }) : null),
      el('div', { class: 'progress' }, el('div', { style: { width: `${pct}%` } })),
      el('div', { class: 'row' }, el('span', { class: 'muted small grow', text: meta }), avatarStack(people))),
    star,
    canReorder ? dragHandle() : null);
    return card;
  }

  function dragHandle() {
    return el('button', { type: 'button', class: 'handle', 'aria-label': t('dragHint'), title: t('dragHint'),
      onclick: (e) => e.stopPropagation() }, icon('grip'));
  }

  /**
   * Pointer/keyboard reordering inside a container. Items carry data-id and
   * data-group; an item only moves among items of its own group.
   * onDrop(ids) receives the full new order when it changed.
   */
  function sortable(container, onDrop) {
    const items = () => [...container.querySelectorAll(':scope > [data-id]')];
    const order = () => items().map((n) => n.dataset.id);
    container.querySelectorAll(':scope > [data-id] .handle').forEach((h) => {
      const item = h.closest('[data-id]');
      h.addEventListener('pointerdown', (e) => {
        if (e.button !== 0) return;
        e.preventDefault();
        e.stopPropagation();
        const before = order().join();
        S.dragging = true;
        item.classList.add('dragging');
        h.setPointerCapture(e.pointerId);
        const move = (ev) => {
          const same = items().filter((n) => n !== item && n.dataset.group === item.dataset.group);
          for (const other of same) {
            const r = other.getBoundingClientRect();
            const mid = r.top + r.height / 2;
            const pos = item.compareDocumentPosition(other);
            if (pos & Node.DOCUMENT_POSITION_FOLLOWING && ev.clientY > mid) other.after(item);
            else if (pos & Node.DOCUMENT_POSITION_PRECEDING && ev.clientY < mid) other.before(item);
          }
        };
        const up = () => {
          h.removeEventListener('pointermove', move);
          h.removeEventListener('pointerup', up);
          h.removeEventListener('pointercancel', up);
          item.classList.remove('dragging');
          S.dragging = false;
          if (order().join() !== before) onDrop(order());
        };
        h.addEventListener('pointermove', move);
        h.addEventListener('pointerup', up);
        h.addEventListener('pointercancel', up);
      });
      h.addEventListener('keydown', (e) => {
        if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
        e.preventDefault();
        const same = items().filter((n) => n.dataset.group === item.dataset.group);
        const i = same.indexOf(item);
        const j = e.key === 'ArrowUp' ? i - 1 : i + 1;
        if (j < 0 || j >= same.length) return;
        if (e.key === 'ArrowUp') same[j].before(item); else same[j].after(item);
        h.focus();
        onDrop(order());
      });
    });
  }

  // ------------------------------------------------------------- detail --
  function renderDetail(id) {
    if (!/^[0-9a-f]{32}$/.test(id || '')) { go('#/lists'); return; }
    if (!S.detail || S.detail.id !== id) { S.detail = null; S.detailText = ''; }
    const head = el('div', { class: 'page-head' });
    const meta = el('div', { class: 'row wrap muted' });
    const box = el('div', { class: 'stack', id: 'items' });
    let kind = 'check';
    const input = el('input', { type: 'text', 'aria-label': t('addItem'), maxlength: '1000' });
    const area = el('textarea', { 'aria-label': t('addNote'), maxlength: '4000', class: 'hidden', rows: '3' });
    const kindChips = el('div', { class: 'chips' });
    const addBtn = el('button', { type: 'submit', class: 'btn', text: t('add') });
    function paintKind() {
      input.classList.toggle('hidden', kind !== 'check');
      area.classList.toggle('hidden', kind !== 'note');
      input.placeholder = t('addItem');
      area.placeholder = t('addNote');
      kindChips.replaceChildren(
        chip(t('checkbox'), kind === 'check', () => { kind = 'check'; paintKind(); input.focus(); }),
        chip(t('note'), kind === 'note', () => { kind = 'note'; paintKind(); area.focus(); }));
    }
    const addForm = el('form', { class: 'addbar', onsubmit: async (e) => {
      e.preventDefault();
      const field = kind === 'check' ? input : area;
      const text = field.value.trim();
      if (!text) return;
      addBtn.disabled = true;
      await guard(async () => {
        const r = await api('POST', `/api/lists/${encodeURIComponent(id)}/items`, { kind, text });
        S.detail = r.data; S.detailText = '';
        field.value = '';
        paint();
      });
      addBtn.disabled = false;
      field.focus();
    } }, kindChips, el('div', { class: 'row' }, el('div', { class: 'grow' }, input, area), addBtn));

    function paint() {
      const l = S.detail;
      if (!l) { box.replaceChildren(el('div', { class: 'spinner' })); return; }
      if (S.dragging) return;
      const people = [l.owner, ...l.visibleTo];
      head.replaceChildren(
        el('div', { class: 'row grow' }, el('a', { class: 'icon-btn', href: '#/lists', 'aria-label': t('back'), title: t('back') }, icon('back')),
          el('div', { class: 'title' }, el('h1', { text: l.name }))),
        el('div', { class: 'row' },
          l.items.some((x) => x.done) ? iconBtn('sweep', t('clearDone'), () => guard(async () => {
            const r = await api('POST', `/api/lists/${encodeURIComponent(id)}/clear-done`);
            S.detail = r.data; paint();
          })) : null,
          el('a', { class: 'icon-btn', href: `#/list/${id}/edit`, 'aria-label': t('editList'), title: t('editList') }, icon('edit')),
          l.canDelete ? iconBtn('delete', t('deleteList'), () => confirmDialog(t('deleteListQ', l.name), t('delete'), () => guard(async () => {
            await api('DELETE', `/api/lists/${encodeURIComponent(id)}`);
            S.detail = null; go('#/lists');
          }))) : null));
      meta.replaceChildren(avatarStack(people, 24),
        el('span', { text: `${t('visibleTo', people.length, people.length === 1 ? t('person') : t('people'))} · ${t('doneCount', l.done, l.total)}` }));
      const notes = l.items.filter((x) => x.kind === 'note');
      const todo = l.items.filter((x) => x.kind === 'check' && !x.done);
      const done = l.items.filter((x) => x.kind === 'check' && x.done);
      const kids = [];
      if (!l.items.length) kids.push(el('p', { class: 'empty', text: t('emptyList') }));
      notes.forEach((x) => kids.push(noteRow(x)));
      todo.forEach((x) => kids.push(checkRow(x, '1')));
      if (done.length) kids.push(el('div', { class: 'section-title', text: t('completed', done.length) }));
      done.forEach((x) => kids.push(checkRow(x, '2')));
      box.replaceChildren(...kids);
      sortable(box, (ids) => guard(async () => {
        const r = await api('POST', `/api/lists/${encodeURIComponent(id)}/order`, { itemIds: ids });
        S.detail = r.data; paint();
      }));
    }
    function noteRow(x) {
      return el('div', { class: 'note', 'data-id': x.id, 'data-group': '0' },
        icon('note'),
        el('div', { class: 'grow stack', style: { gap: '4px' } },
          el('div', { class: 'text', role: 'button', tabindex: '0', text: x.text, onclick: () => editItem(x),
            onkeydown: (e) => { if (e.key === 'Enter') editItem(x); } }),
          el('div', { class: 'meta', text: t('noteBy', x.createdByName) })),
        dragHandle());
    }
    function checkRow(x, group) {
      const toggle = () => guard(async () => {
        const r = await api('PUT', `/api/lists/${encodeURIComponent(id)}/items/${encodeURIComponent(x.id)}`, { done: !x.done });
        S.detail = r.data; paint();
      });
      const cb = el('input', { type: 'checkbox', class: 'check', checked: x.done, 'aria-label': x.text, onchange: toggle });
      return el('div', { class: `item${x.done ? ' done' : ''}`, 'data-id': x.id, 'data-group': group },
        cb,
        el('span', { class: 'text', text: x.text, onclick: () => cb.click() }),
        x.done && x.doneByName ? el('span', { class: 'by', text: x.doneByName }) : null,
        iconBtn('edit', t('editItem'), () => editItem(x)),
        dragHandle());
    }
    // draft / expected: reopening after a conflict keeps the user's text and
    // compares against the text they have now seen.
    function editItem(x, draft = null, expected = null) {
      const multi = x.kind === 'note';
      const f = multi ? el('textarea', { rows: '5', maxlength: '4000' }) : el('input', { type: 'text', maxlength: '1000' });
      f.value = draft ?? x.text;
      // The text shown when the editor opened: the server refuses the save
      // (item_text_conflict) if someone changed it in the meantime.
      const original = expected ?? x.text;
      const dlg = dialog(t('editItem'), [f], [
        el('button', { type: 'button', class: 'btn danger', text: t('delete'), onclick: () => { dlg.close(); guard(async () => {
          const r = await api('DELETE', `/api/lists/${encodeURIComponent(id)}/items/${encodeURIComponent(x.id)}`);
          S.detail = r.data; paint();
        }); } }),
        el('button', { type: 'button', class: 'btn secondary', text: t('cancel'), onclick: () => dlg.close() }),
        el('button', { type: 'button', class: 'btn', text: t('save'), onclick: () => {
          const text = f.value.trim();
          if (!text) return;
          dlg.close();
          saveText(x, text, original);
        } }),
      ]);
      f.focus();
    }
    function saveText(x, text, expected) {
      guard(async () => {
        try {
          const r = await api('PUT', `/api/lists/${encodeURIComponent(id)}/items/${encodeURIComponent(x.id)}`, { text, expectedText: expected });
          S.detail = r.data; paint();
        } catch (e) {
          if (!(e instanceof ApiError) || e.code !== 'item_text_conflict' || !e.body) throw e;
          textConflict(x, text, String(e.body.currentText ?? ''));
        }
      });
    }
    // Someone changed the text while this user was editing it: nothing was
    // saved. Show both versions and let the user decide; the draft is kept.
    function textConflict(x, mine, current) {
      guard(async () => { if (await loadDetail(id)) paint(); });
      const box = (label, text) => el('div', { class: 'stack', style: { gap: '4px' } },
        el('b', { class: 'small', text: label }), el('pre', { class: 'conflict-text', text }));
      const d = dialog(t('conflictTitle'), [
        el('p', { class: 'muted small', text: t('conflictText') }),
        box(t('conflictCurrent'), current), box(t('conflictMine'), mine),
      ], [
        el('button', { type: 'button', class: 'btn secondary', text: t('conflictKeep'), onclick: () => d.close() }),
        el('button', { type: 'button', class: 'btn secondary', text: t('conflictEdit'), onclick: () => { d.close(); editItem(x, mine, current); } }),
        el('button', { type: 'button', class: 'btn', text: t('conflictUseMine'), onclick: () => { d.close(); saveText(x, mine, current); } }),
      ]);
    }

    shell('lists', head, meta, box, addForm);
    paintKind();
    paint();
    view = {
      update: async () => {
        try { if (await loadDetail(id)) paint(); }
        catch (e) { if (e instanceof ApiError && e.code === 'not_found') { toast(t('eNotFound')); go('#/lists'); } else throw e; }
      },
    };
    guard(() => view.update());
  }

  // ------------------------------------------------------- list editor --
  async function renderListEditor(id) {
    if (id && !/^[0-9a-f]{32}$/.test(id)) { go('#/lists'); return; }
    view = null;
    let existing = null;
    if (id) {
      const ok = await guard(async () => { await loadDetail(id); return true; });
      if (!ok) { go('#/lists'); return; }
      existing = S.detail;
    }
    const isOwner = !id || existing.canManage;
    const canShare = S.me.canShare || S.me.isAdmin;
    if (canShare) await guard(async () => { S.directory = (await api('GET', '/api/users')).data; });
    const name = el('input', { type: 'text', maxlength: '80', value: existing ? existing.name : '', disabled: !isOwner, id: 'ln' });
    let color = existing ? existing.color : 'blue';
    const selected = new Set(existing ? existing.visibleTo.map((u) => u.id) : []);
    const owner = existing ? existing.owner : S.me;
    const candidates = new Map();
    S.directory.forEach((u) => candidates.set(u.id, u));
    if (existing) existing.visibleTo.forEach((u) => { if (!candidates.has(u.id)) candidates.set(u.id, u); });
    candidates.delete(S.me.id); candidates.delete(owner.id);

    const swatchBox = swatches(Object.keys(LIST_COLORS), () => color, (k) => LIST_COLORS[k], (k) => { color = k; }, !isOwner, false);
    const people = el('div', { class: 'card' });
    function paintPeople() {
      people.replaceChildren(
        el('div', { class: 'person' }, avatar(owner),
          el('div', { class: 'who' }, el('b', { text: owner.id === S.me.id ? t('you', owner.displayName) : owner.displayName }),
            el('span', { class: 'muted small', text: t('owner') })),
          el('span', { class: 'muted', 'aria-label': t('owner') }, icon('lock'))),
        ...[...candidates.values()].map((u) => {
          const checked = selected.has(u.id);
          const cb = el('input', { type: 'checkbox', class: 'check', checked, id: `v-${u.id}`,
            disabled: !(isOwner && (canShare || checked)),
            onchange: () => { if (cb.checked) selected.add(u.id); else selected.delete(u.id); } });
          return el('label', { class: 'person', for: `v-${u.id}` }, avatar(u),
            el('div', { class: 'who' }, el('b', { text: u.displayName }), el('span', { class: 'muted small', text: `@${u.username}` })), cb);
        }));
    }
    paintPeople();
    const saveBtn = el('button', { type: 'button', class: 'btn', text: t('save'), onclick: () => guard(async () => {
      const body = { name: name.value.trim(), color, visibleTo: [...selected] };
      if (!body.name) { name.focus(); return; }
      saveBtn.disabled = true;
      try {
        const r = id ? await api('PUT', `/api/lists/${encodeURIComponent(id)}`, body) : await api('POST', '/api/lists', body);
        S.detail = r.data; S.detailText = '';
        toast(t('saved'));
        go(`#/list/${r.data.id}`);
      } finally { saveBtn.disabled = false; }
    }) });

    shell('lists',
      el('div', { class: 'page-head' },
        el('div', { class: 'row grow' }, el('a', { class: 'icon-btn', href: id ? `#/list/${id}` : '#/lists', 'aria-label': t('cancel'), title: t('cancel') }, icon('close')),
          el('h1', { text: id ? t('editList') : t('newList') })),
        isOwner ? saveBtn : null),
      !isOwner ? el('p', { class: 'muted', text: t('notOwner') }) : null,
      el('label', { class: 'field', for: 'ln' }, t('name'), name),
      el('div', { class: 'stack' }, el('h3', { text: t('color') }), swatchBox),
      el('div', { class: 'stack' },
        el('div', { class: 'row' }, el('div', { class: 'grow' }, el('h3', { text: t('visibility') }), el('span', { class: 'muted small', text: t('visibilityHint') })),
          isOwner && canShare && candidates.size ? el('button', { type: 'button', class: 'btn ghost', text: t('selectAll'),
            onclick: () => { candidates.forEach((u) => selected.add(u.id)); paintPeople(); } }) : null),
        !canShare ? el('span', { class: 'muted small', text: t('shareDisabled') }) : null,
        people),
      id && existing.canDelete ? el('button', { type: 'button', class: 'btn danger block', text: t('deleteList'),
        onclick: () => confirmDialog(t('deleteListQ', existing.name), t('delete'), () => guard(async () => {
          await api('DELETE', `/api/lists/${encodeURIComponent(id)}`);
          S.detail = null; go('#/lists');
        })) }) : null);
    if (isOwner) name.focus();
  }

  function swatches(keys, getSel, colorOf, onPick, disabled, round) {
    const box = el('div', { class: 'swatches', role: 'radiogroup', style: { '--n': String(keys.length) } });
    function paint() {
      box.replaceChildren(...keys.map((k) => {
        const sel = getSel() === k;
        return el('button', { type: 'button', class: `swatch${round ? ' round' : ''}`, role: 'radio', 'aria-checked': String(sel),
          'aria-label': t('colors')[k] || k, title: t('colors')[k] || k, disabled,
          style: { backgroundColor: colorOf(k) }, onclick: () => { onPick(k); paint(); } }, sel ? icon('check') : null);
      }));
    }
    paint();
    return box;
  }

  // -------------------------------------------------------------- users --
  function renderUsers() {
    const box = el('div', { class: 'stack' });
    const stats = el('div', { class: 'stats' });
    function paint() {
      const u = S.users;
      stats.replaceChildren(stat(u.length, t('users')), stat(u.filter((x) => x.isAdmin).length, t('admins')),
        stat(u.filter((x) => !x.active).length, t('disabled')));
      box.replaceChildren(...u.map((x) => {
        const role = !x.active ? ['off', t('roleOff')] : x.isAdmin ? ['admin', t('roleAdmin')] : ['', t('roleUser')];
        const perm = x.isAdmin ? t('permAll') : x.canCreate && x.canShare ? t('permCreateShare') : x.canCreate ? t('permCreate') : t('permUse');
        return el('a', { class: 'list-card', href: `#/user/${x.id}`, style: { textDecoration: 'none', color: 'inherit' } },
          avatar(x, 44),
          el('div', { class: 'body' },
            el('div', { class: 'row' }, el('b', { text: x.displayName }), el('span', { class: `role ${role[0]}`, text: role[1] }),
              x.mfaEnabled ? el('span', { class: 'role admin', text: t('mfaBadge') }) : null),
            el('span', { class: 'muted small', text: `@${x.username} · ${perm}` })));
      }));
    }
    function stat(n, label) { return el('div', { class: 'stat' }, el('b', { text: String(n) }), el('span', { class: 'muted small', text: label })); }
    shell('users',
      el('div', { class: 'page-head' }, el('h1', { text: t('users') }),
        el('a', { class: 'btn', href: '#/user/new' }, icon('userAdd'), t('newUser'))),
      stats, box);
    paint();
    view = { update: async () => { if (await loadUsers()) paint(); } };
    guard(() => view.update());
  }

  function genPassword() {
    const alphabet = 'abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789';
    const out = [];
    const buf = new Uint32Array(16);
    crypto.getRandomValues(buf);
    for (const v of buf) out.push(alphabet[v % alphabet.length]);
    return out.join('');
  }

  async function renderUserEditor(id) {
    if (id && !/^[0-9a-f]{32}$/.test(id)) { go('#/users'); return; }
    view = null;
    if (!S.users.length) await guard(loadUsers);
    const orig = id ? S.users.find((u) => u.id === id) : null;
    if (id && !orig) { go('#/users'); return; }
    const isSelf = id === S.me.id;
    const f = orig ? { ...orig } : { username: '', displayName: '', isAdmin: false, active: true, canCreate: true, canShare: true, canDeleteOthers: false, mustChangePassword: true, color: null };
    let generated = null;

    const disp = el('input', { type: 'text', id: 'ud', maxlength: '40', value: f.displayName, oninput: () => { f.displayName = disp.value; } });
    const uname = el('input', { type: 'text', id: 'un', maxlength: '32', value: f.username, autocapitalize: 'none', spellcheck: 'false',
      oninput: () => { uname.value = uname.value.toLowerCase().replace(/[^a-z0-9._-]/g, ''); f.username = uname.value; } });
    const pw = passwordInput('up', 'new-password', id ? t('pwKeep') : t('pwRules'));
    const must = el('input', { type: 'checkbox', class: 'check', id: 'um', checked: f.mustChangePassword, onchange: () => { f.mustChangePassword = must.checked; } });
    const roleChips = el('div', { class: 'chips' });
    function paintRole() {
      roleChips.replaceChildren(chip(t('roleUser'), !f.isAdmin, () => { f.isAdmin = false; paintRole(); }),
        chip(t('roleAdmin'), f.isAdmin, () => { f.isAdmin = true; paintRole(); }));
    }
    paintRole();
    const mfaReq = el('input', { type: 'checkbox', role: 'switch', id: 'p-mfa', checked: !!f.mfaRequired, onchange: () => { f.mfaRequired = mfaReq.checked; } });
    const perms = el('div', { class: 'card' },
      el('label', { class: 'perm', for: 'p-mfa' },
        el('div', { class: 'who' }, el('b', { text: t('mfaReqUser') }), el('div', { class: 'muted small', text: orig && orig.mfaEnabled ? t('mfaOn') : t('mfaOff') })),
        el('span', { class: 'switch' }, mfaReq, el('span'))),
      permRow(t('pActive'), t('pActiveD'), 'active', isSelf),
      permRow(t('pCreate'), t('pCreateD'), 'canCreate'),
      permRow(t('pShare'), t('pShareD'), 'canShare'),
      permRow(t('pDelete'), t('pDeleteD'), 'canDeleteOthers'));
    function permRow(title, desc, key, disabled) {
      const inp = el('input', { type: 'checkbox', role: 'switch', checked: f[key], disabled, id: `p-${key}`, onchange: () => { f[key] = inp.checked; } });
      return el('label', { class: 'perm', for: `p-${key}` },
        el('div', { class: 'who' }, el('b', { text: title }), el('div', { class: 'muted small', text: desc })),
        el('span', { class: 'switch' }, inp, el('span')));
    }
    const colors = swatches(Object.keys(USER_COLORS), () => f.color, (k) => USER_COLORS[k], (k) => { f.color = k; }, false, true);
    const photo = orig ? photoEditor(() => S.users.find((u) => u.id === id) || orig,
      async (blob) => { await api('PUT', `/api/admin/users/${encodeURIComponent(id)}/avatar`, blob); await loadUsers(); if (isSelf) await loadMe(); },
      async () => { await api('DELETE', `/api/admin/users/${encodeURIComponent(id)}/avatar`); await loadUsers(); if (isSelf) await loadMe(); }) : null;

    const saveBtn = el('button', { type: 'button', class: 'btn', text: t('save'), onclick: () => guard(async () => {
      const p = pw.input.value;
      if (!id && p.length < 10) { toast(t('ePwShort')); return; }
      if (p && p.length < 10) { toast(t('ePwShort')); return; }
      const body = {
        username: f.username, displayName: f.displayName || f.username, isAdmin: f.isAdmin, active: f.active,
        canCreate: f.canCreate, canShare: f.canShare, canDeleteOthers: f.canDeleteOthers, mustChangePassword: f.mustChangePassword,
        mfaRequired: !!f.mfaRequired,
      };
      if (f.color) body.color = f.color;
      if (p) body.password = p;
      saveBtn.disabled = true;
      try {
        if (id) await api('PUT', `/api/admin/users/${encodeURIComponent(id)}`, body);
        else await api('POST', '/api/admin/users', body);
        await loadUsers();
        if (isSelf) await loadMe();
        pw.input.value = '';
        if (p && p === generated) {
          const code = el('div', { class: 'mono', text: p });
          const dlg = dialog(null, [el('p', { text: t('tempPw') }), code], [
            el('button', { type: 'button', class: 'btn secondary', text: t('copy'), onclick: async () => {
              try { await navigator.clipboard.writeText(p); toast(t('copied')); } catch { /* not allowed */ }
            } }),
            el('button', { type: 'button', class: 'btn', text: t('ok'), onclick: () => { dlg.close(); go('#/users'); } }),
          ], false);
        } else {
          toast(t('saved'));
          go('#/users');
        }
      } finally { saveBtn.disabled = false; }
    }) });

    shell('users',
      el('div', { class: 'page-head' },
        el('div', { class: 'row grow' }, el('a', { class: 'icon-btn', href: '#/users', 'aria-label': t('back'), title: t('back') }, icon('back')),
          el('h1', { text: id ? t('editUser') : t('newUser') })),
        saveBtn),
      orig ? el('div', { class: 'stack' }, photo,
        el('span', { class: 'muted small', text: orig.lastLogin ? t('lastLogin', fmtDate(orig.lastLogin)) : t('never') }))
        : el('p', { class: 'muted small', text: t('photoAfterCreate') }),
      el('div', { class: 'stack' }, el('h3', { text: t('avatarColor') }), colors),
      el('label', { class: 'field', for: 'ud' }, t('displayName'), disp),
      el('label', { class: 'field', for: 'un' }, t('username'), uname),
      el('div', { class: 'stack' },
        el('label', { class: 'field', for: 'up' }, t('newPassword'),
          el('div', { class: 'row' }, el('div', { class: 'grow' }, pw.wrap),
            el('button', { type: 'button', class: 'btn secondary', text: t('generate'), onclick: () => {
              generated = genPassword(); pw.input.value = generated; pw.input.type = 'text';
              f.mustChangePassword = true; must.checked = true;
            } }))),
        el('label', { class: 'row', for: 'um' }, must, el('span', { text: t('mustChange') }))),
      el('div', { class: 'stack' }, el('h3', { text: t('role') }), roleChips),
      el('div', { class: 'stack' }, el('h3', { text: t('permissions') }), perms),
      orig && orig.mfaEnabled && !isSelf ? el('button', { type: 'button', class: 'btn secondary block', text: t('resetMfa'),
        onclick: () => confirmDialog(t('resetMfaQ', orig.displayName), t('resetMfa'), async () => {
          const a = await reauthDialog();
          if (!a) return;
          await guard(async () => {
            await api('POST', `/api/admin/users/${encodeURIComponent(id)}/mfa/reset`, a);
            await loadUsers(); toast(t('saved')); renderUserEditor(id);
          });
        }) }) : null,
      orig && !isSelf ? el('div', { class: 'stack' }, el('h3', { text: t('sessions') }), accessList(`/api/admin/users/${encodeURIComponent(id)}`, false, orig.displayName, orig.active)) : null,
      id && !isSelf ? el('button', { type: 'button', class: 'btn danger block', text: t('removeUser'),
        onclick: () => confirmDialog(t('removeUserQ', orig.displayName), t('delete'), () => guard(async () => {
          await api('DELETE', `/api/admin/users/${encodeURIComponent(id)}`);
          await loadUsers(); go('#/users');
        })) }) : null);
  }

  // ----------------------------------------------------------- settings --
  function renderSettings() {
    view = null;
    const me = S.me;
    const photo = photoEditor(() => S.me,
      async (blob) => { await api('PUT', '/api/me/avatar', blob); await loadMe(); S.listsText = ''; },
      async () => { await api('DELETE', '/api/me/avatar'); await loadMe(); S.listsText = ''; });
    const colors = swatches(Object.keys(USER_COLORS), () => S.me.color, (k) => USER_COLORS[k], (k) => guard(async () => {
      S.me = (await api('PUT', '/api/me', { color: k })).data;
      photo.refresh();
    }), false, true);
    const themeChips = el('div', { class: 'chips' });
    function paintTheme() {
      const cur = store.get('hestia.theme') || 'system';
      themeChips.replaceChildren(...[['system', t('themeSystem')], ['light', t('themeLight')], ['dark', t('themeDark')]]
        .map(([k, label]) => chip(label, cur === k, () => { store.set('hestia.theme', k); applyTheme(); paintTheme(); })));
    }
    paintTheme();
    const langChips = el('div', { class: 'chips' });
    const curLang = store.get('hestia.lang') || '';
    langChips.replaceChildren(...[['', t('langSystem')], ['en', 'English'], ['it', 'Italiano']]
      .map(([k, label]) => chip(label, curLang === k, () => { store.set('hestia.lang', k); pickLang(); renderSettings(); })));

    shell('settings',
      el('h1', { text: t('settings') }),
      section(t('account'),
        el('div', {}, el('b', { text: me.displayName }), el('div', { class: 'muted small', text: t('signedInAs', `@${me.username}`) })),
        el('a', { class: 'btn secondary block', href: '#/password', text: t('changePw') }),
        el('button', { type: 'button', class: 'btn secondary block', onclick: () => guard(async () => {
          try { await api('POST', '/api/logout'); } finally { endSession(); go('#/login'); }
        }) }, icon('logout'), t('signOut'))),
      section(t('profile'), photo, el('span', { class: 'muted small', text: t('photoHint') }), el('h3', { text: t('avatarColor') }), colors),
      securitySection(),
      section(t('sessions'), accessList('/api/me', true)),
      section(t('theme'), themeChips),
      section(t('language'), langChips));
  }
  function section(title, ...kids) {
    return el('section', { class: 'stack' }, el('h3', { text: title, style: { color: 'var(--primary)' } }), el('div', { class: 'panel' }, kids));
  }

  // --------------------------------------------------------- password --
  function renderPassword() {
    view = null;
    const forced = !S.me || S.me.pending || S.me.mustChangePassword;
    const cur = passwordInput('pc', 'current-password');
    const n1 = passwordInput('pn', 'new-password', t('pwRules'));
    const n2 = passwordInput('pr', 'new-password');
    const err = el('p', { class: 'small', style: { color: 'var(--danger)', margin: 0 } });
    const btn = el('button', { type: 'submit', class: 'btn', text: t('save') });
    const form = el('form', { class: 'stack', style: { gap: '16px' }, onsubmit: async (e) => {
      e.preventDefault();
      err.textContent = '';
      if (n1.input.value !== n2.input.value) { err.textContent = t('pwMismatch'); return; }
      if (n1.input.value.length < 10) { err.textContent = t('ePwShort'); return; }
      btn.disabled = true;
      const ok = await guard(async () => {
        await api('POST', '/api/me/password', { current: cur.input.value, new: n1.input.value });
        return true;
      });
      btn.disabled = false;
      [cur, n1, n2].forEach((x) => { x.input.value = ''; });
      if (ok) { toast(t('pwChanged')); S.me = null; await guard(loadMe); go('#/lists'); }
    } },
    forced ? el('p', { class: 'muted', text: t('mustChangeText') }) : null,
    el('label', { class: 'field', for: 'pc' }, t('currentPw'), cur.wrap),
    el('label', { class: 'field', for: 'pn' }, t('newPassword'), n1.wrap),
    el('label', { class: 'field', for: 'pr' }, t('repeatPw'), n2.wrap),
    err, btn);
    const head = el('div', { class: 'page-head' },
      el('div', { class: 'row grow' }, forced ? null : el('a', { class: 'icon-btn', href: '#/settings', 'aria-label': t('back') }, icon('back')),
        el('h1', { text: forced ? t('mustChangeTitle') : t('changePw') })),
      forced ? el('button', { type: 'button', class: 'btn secondary', onclick: () => guard(async () => {
        try { await api('POST', '/api/logout'); } finally { endSession(); go('#/login'); }
      }) }, icon('logout'), t('signOut')) : null);
    if (forced) {
      $app().replaceChildren(el('main', { class: 'main' }, el('div', { class: 'page' }, head, form)));
    } else {
      shell('settings', head, form);
    }
    cur.input.focus();
  }

  // ------------------------------------------------------------ dialogs --
  function closeDialogs() { document.querySelectorAll('dialog').forEach((d) => { d.close(); d.remove(); }); }
  function dialog(title, body, actions, dismissable = true) {
    const d = el('dialog', { 'aria-label': title || '' },
      el('div', { class: 'dlg' }, title ? el('h2', { text: title }) : null, body, el('div', { class: 'actions' }, actions)));
    d.addEventListener('close', () => d.remove());
    if (!dismissable) d.addEventListener('cancel', (e) => e.preventDefault());
    document.body.append(d);
    d.showModal();
    return d;
  }
  function confirmDialog(text, confirmLabel, onConfirm) {
    const d = dialog(null, [el('p', { text })], [
      el('button', { type: 'button', class: 'btn secondary', text: t('cancel'), onclick: () => d.close() }),
      el('button', { type: 'button', class: 'btn danger', text: confirmLabel, onclick: () => { d.close(); onConfirm(); } }),
    ]);
  }

  // ------------------------------------------------- photo + crop --
  /** Avatar with add/change/remove buttons; returns a node with refresh(). */
  function photoEditor(getUser, upload, remove) {
    const wrap = el('div', { class: 'row wrap' });
    const file = el('input', { type: 'file', accept: 'image/*', class: 'hidden', onchange: async () => {
      const fl = file.files && file.files[0];
      file.value = '';
      if (!fl) return;
      if (fl.size > 30 * 1024 * 1024) { toast(t('eImage')); return; }
      const blob = await cropDialog(fl);
      if (!blob) return;
      await guard(async () => { await upload(blob); paint(); });
    } });
    function paint() {
      const u = getUser();
      wrap.replaceChildren(avatar(u, 64),
        el('div', { class: 'stack', style: { gap: '4px' } },
          el('button', { type: 'button', class: 'btn ghost', text: u.avatarVersion > 0 ? t('changePhoto') : t('addPhoto'), onclick: () => file.click() }),
          u.avatarVersion > 0 ? el('button', { type: 'button', class: 'btn ghost', style: { color: 'var(--danger)' }, text: t('removePhoto'),
            onclick: () => guard(async () => { await remove(); paint(); }) }) : null),
        file);
    }
    paint();
    wrap.refresh = paint;
    return wrap;
  }

  /** Lets the user move/zoom the photo inside a circle; resolves a 256 px JPEG Blob or null. */
  function cropDialog(fileObj) {
    return new Promise((resolve) => {
      const url = URL.createObjectURL(fileObj);
      const img = new Image();
      img.onerror = () => { URL.revokeObjectURL(url); toast(t('eImage')); resolve(null); };
      img.onload = () => {
        const canvas = el('canvas');
        const box = el('div', { class: 'crop' }, canvas);
        const zoomIn = el('input', { type: 'range', min: '1', max: '6', step: '0.01', value: '1', 'aria-label': t('zoom') });
        let zoom = 1; let ox = 0; let oy = 0; let size = 0; let base = 1; let done = false;
        const finish = (v) => { if (done) return; done = true; URL.revokeObjectURL(url); resolve(v); };
        const circle = () => size * 0.86;
        function clamp() {
          const k = base * zoom;
          const mx = Math.max(0, (img.naturalWidth * k - circle()) / 2);
          const my = Math.max(0, (img.naturalHeight * k - circle()) / 2);
          ox = Math.min(mx, Math.max(-mx, ox));
          oy = Math.min(my, Math.max(-my, oy));
        }
        function draw() {
          const dpr = window.devicePixelRatio || 1;
          size = box.clientWidth;
          if (!size) return;
          canvas.width = size * dpr; canvas.height = size * dpr;
          base = circle() / Math.min(img.naturalWidth, img.naturalHeight);
          clamp();
          const c = canvas.getContext('2d');
          c.setTransform(dpr, 0, 0, dpr, 0, 0);
          c.fillStyle = '#000'; c.fillRect(0, 0, size, size);
          const k = base * zoom;
          const w = img.naturalWidth * k; const h = img.naturalHeight * k;
          c.drawImage(img, size / 2 + ox - w / 2, size / 2 + oy - h / 2, w, h);
          const r = circle() / 2;
          c.fillStyle = 'rgba(0,0,0,0.6)';
          c.beginPath(); c.rect(0, 0, size, size); c.arc(size / 2, size / 2, r, 0, Math.PI * 2, true); c.fill('evenodd');
          c.strokeStyle = '#fff'; c.lineWidth = 2;
          c.beginPath(); c.arc(size / 2, size / 2, r, 0, Math.PI * 2); c.stroke();
        }
        function setZoom(z, ax = 0, ay = 0) {
          const nz = Math.min(6, Math.max(1, z));
          const f = nz / zoom;
          ox = (ox - ax) * f + ax; oy = (oy - ay) * f + ay;
          zoom = nz; zoomIn.value = String(nz);
          draw();
        }
        const pointers = new Map();
        let pinch = 0;
        box.addEventListener('pointerdown', (e) => { box.setPointerCapture(e.pointerId); pointers.set(e.pointerId, { x: e.clientX, y: e.clientY }); });
        box.addEventListener('pointermove', (e) => {
          const p = pointers.get(e.pointerId);
          if (!p) return;
          if (pointers.size === 1) { ox += e.clientX - p.x; oy += e.clientY - p.y; draw(); }
          p.x = e.clientX; p.y = e.clientY;
          if (pointers.size === 2) {
            const [a, b] = [...pointers.values()];
            const d = Math.hypot(a.x - b.x, a.y - b.y);
            if (pinch) setZoom(zoom * (d / pinch));
            pinch = d;
          }
        });
        const end = (e) => { pointers.delete(e.pointerId); pinch = 0; };
        box.addEventListener('pointerup', end);
        box.addEventListener('pointercancel', end);
        box.addEventListener('wheel', (e) => {
          e.preventDefault();
          const r = box.getBoundingClientRect();
          setZoom(zoom * (e.deltaY < 0 ? 1.1 : 1 / 1.1), e.clientX - r.left - r.width / 2, e.clientY - r.top - r.height / 2);
        }, { passive: false });
        zoomIn.addEventListener('input', () => setZoom(Number(zoomIn.value)));

        const d = dialog(t('cropTitle'), [box, el('p', { class: 'muted small', style: { margin: 0 }, text: t('cropHint') }), zoomIn], [
          el('button', { type: 'button', class: 'btn secondary', text: t('cancel'), onclick: () => { d.close(); } }),
          el('button', { type: 'button', class: 'btn', text: t('usePhoto'), onclick: () => {
            const k = base * zoom;
            const imgLeft = size / 2 + ox - (img.naturalWidth * k) / 2;
            const imgTop = size / 2 + oy - (img.naturalHeight * k) / 2;
            const sx = ((size - circle()) / 2 - imgLeft) / k;
            const sy = ((size - circle()) / 2 - imgTop) / k;
            const side = circle() / k;
            const out = document.createElement('canvas');
            out.width = 256; out.height = 256;
            const oc = out.getContext('2d');
            oc.fillStyle = '#fff'; oc.fillRect(0, 0, 256, 256);
            oc.drawImage(img, sx, sy, side, side, 0, 0, 256, 256);
            out.toBlob((b) => { d.close(); finish(b); }, 'image/jpeg', 0.9);
          } }),
        ]);
        d.addEventListener('close', () => finish(null));
        requestAnimationFrame(draw);
      };
      img.src = url;
    });
  }

  // ------------------------------------------------ re-auth + helpers --
  /** Asks password (+ 2FA code when enabled); resolves {password, code} or null. */
  function reauthDialog(title, extra = []) {
    return new Promise((resolve) => {
      const pw = passwordInput('ra-pw', 'current-password');
      const code = el('input', { type: 'text', id: 'ra-code', inputmode: 'numeric', autocomplete: 'one-time-code', spellcheck: 'false' });
      let done = false;
      const finish = (v) => { if (!done) { done = true; resolve(v); } };
      const ok = el('button', { type: 'button', class: 'btn', text: t('ok'), onclick: () => {
        if (!pw.input.value) { pw.input.focus(); return; }
        const v = { password: pw.input.value, code: code.value.trim() };
        d.close(); finish(v);
      } });
      const d = dialog(title || t('confirmTitle'), [
        ...extra,
        el('label', { class: 'field', for: 'ra-pw' }, t('currentPwShort'), pw.wrap),
        S.me.mfaEnabled ? el('label', { class: 'field', for: 'ra-code' }, t('codeShort'), code) : null,
      ], [el('button', { type: 'button', class: 'btn secondary', text: t('cancel'), onclick: () => d.close() }), ok]);
      d.addEventListener('close', () => finish(null));
      d.addEventListener('keydown', (e) => { if (e.key === 'Enter' && e.target.tagName === 'INPUT') { e.preventDefault(); ok.click(); } });
      pw.input.focus();
    });
  }

  function recoveryDialog(codes) {
    const text = codes.join('\n');
    const d = dialog(t('recoveryTitle'), [
      el('p', { text: t('recoveryText') }),
      el('div', { class: 'mono codes' }, codes.map((c) => el('div', { text: c }))),
    ], [
      el('button', { type: 'button', class: 'btn secondary', text: t('copy'), onclick: async () => {
        try { await navigator.clipboard.writeText(text); toast(t('copied')); } catch { /* not allowed */ }
      } }),
      el('button', { type: 'button', class: 'btn secondary', text: t('download'), onclick: () => {
        saveBlob(new Blob([`Hestia recovery codes (${S.me.username})\n\n${text}\n`], { type: 'text/plain' }), 'hestia-recovery-codes.txt');
      } }),
      el('button', { type: 'button', class: 'btn', text: t('ok'), onclick: () => d.close() }),
    ], false);
    return d;
  }

  function saveBlob(blob, name) {
    const url = URL.createObjectURL(blob);
    const a = el('a', { href: url, download: name, class: 'hidden' });
    document.body.append(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10000);
  }

  function ago(iso) {
    if (!iso || iso.startsWith('0001')) return '—';
    return fmtDate(iso);
  }

  function shortUA(ua) {
    if (!ua) return '—';
    const b = /(Firefox|Edg|OPR|Chrome|Safari)\/[\d.]+/.exec(ua);
    const os = /(Windows|Android|iPhone|iPad|Mac OS X|Linux)/.exec(ua);
    return [b ? b[1].replace('Edg', 'Edge').replace('OPR', 'Opera') : '', os ? os[1].replace('Mac OS X', 'macOS') : ''].filter(Boolean).join(' · ') || ua.slice(0, 40);
  }

  // ----------------------------------------------------- login: 2FA step --
  function renderLoginMfa(ticket) {
    view = null;
    const code = el('input', { type: 'text', id: 'mc', inputmode: 'numeric', autocomplete: 'one-time-code', spellcheck: 'false', maxlength: '20' });
    const btn = el('button', { class: 'btn block', type: 'submit', text: t('verify') });
    const form = el('form', { onsubmit: async (e) => {
      e.preventDefault();
      btn.disabled = true;
      try {
        const r = await api('POST', '/api/login/mfa', { ticket, code: code.value.trim() });
        startSession(r.data.user);
        go(S.me.mustChangePassword ? '#/password' : '#/lists');
      } catch (err) {
        if (err instanceof ApiError && err.code === 'login_expired') { toast(t('eTicket')); renderLogin(); return; }
        toast(err instanceof ApiError ? errorText(err.code) : String(err));
        code.select();
      } finally { btn.disabled = false; }
    } },
    el('span', { class: 'logo' }, icon('shield')),
    el('div', { class: 'stack' }, el('h1', { text: t('mfaTitle') }), el('p', { class: 'muted', style: { margin: 0 }, text: t('mfaLoginText') })),
    el('label', { class: 'field', for: 'mc' }, t('mfaCodeLabel'), code),
    btn,
    el('p', { class: 'muted small', style: { margin: 0 }, text: t('useRecovery') }));
    $app().replaceChildren(el('div', { class: 'login' }, form));
    code.focus();
  }

  // ------------------------------------------------------ MFA enrolment --
  async function mfaSetupFlow(container, onDone) {
    const r = await api('POST', '/api/me/mfa/setup');
    const s = r.data;
    const code = el('input', { type: 'text', id: 'ms', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: '8', spellcheck: 'false' });
    const btn = el('button', { type: 'submit', class: 'btn', text: t('verify') });
    container.replaceChildren(el('form', { class: 'stack', onsubmit: async (e) => {
      e.preventDefault();
      btn.disabled = true;
      try {
        const res = await api('POST', '/api/me/mfa/enable', { code: code.value.trim() });
        await loadMe();
        recoveryDialog(res.data.recoveryCodes).addEventListener('close', onDone);
      } catch (err) {
        toast(err instanceof ApiError ? errorText(err.code) : String(err));
        code.select();
      } finally { btn.disabled = false; }
    } },
    el('p', { style: { margin: 0 }, text: t('mfaScan') }),
    el('img', { class: 'qr', src: s.qr, alt: 'QR', width: '220', height: '220' }),
    el('p', { class: 'muted small', style: { margin: 0 }, text: t('mfaManual') }),
    el('div', { class: 'mono', text: s.secret }),
    el('label', { class: 'field', for: 'ms' }, t('mfaEnter'), code),
    btn));
    code.focus();
  }

  function renderMfaRequired() {
    view = null;
    const box = el('div', { class: 'stack' });
    const page = el('main', { class: 'main' }, el('div', { class: 'page' },
      el('div', { class: 'page-head' }, el('h1', { text: t('mfaTitle') }),
        el('button', { type: 'button', class: 'btn secondary', onclick: () => guard(async () => {
          try { await api('POST', '/api/logout'); } finally { endSession(); go('#/login'); }
        }) }, icon('logout'), t('signOut'))),
      el('p', { class: 'muted', text: t('mfaRequiredText') }), box));
    $app().replaceChildren(page);
    guard(() => mfaSetupFlow(box, async () => { await guard(loadMe); go('#/lists'); }));
  }

  // ------------------------------------------- settings: security block --
  function securitySection() {
    const body = el('div', { class: 'stack' });
    async function paint() {
      const st = (await api('GET', '/api/me/mfa')).data;
      const kids = [el('div', { class: 'row' }, icon('shield'),
        el('b', { class: 'grow', text: st.enabled ? t('mfaOn') : t('mfaOff') }))];
      if (st.enabled) {
        kids.push(el('span', { class: 'muted small', text: t('recoveryLeft', st.recoveryLeft) }));
        kids.push(el('div', { class: 'row wrap' },
          el('button', { type: 'button', class: 'btn secondary', text: t('mfaRegen'), onclick: async () => {
            const a = await reauthDialog();
            if (!a) return;
            await guard(async () => { recoveryDialog((await api('POST', '/api/me/mfa/recovery', a)).data.recoveryCodes); await paint(); });
          } }),
          st.required ? null : el('button', { type: 'button', class: 'btn ghost', style: { color: 'var(--danger)' }, text: t('mfaDisable'), onclick: async () => {
            const a = await reauthDialog();
            if (!a) return;
            await guard(async () => { await api('POST', '/api/me/mfa/disable', a); await loadMe(); await paint(); });
          } })));
      } else {
        kids.push(el('button', { type: 'button', class: 'btn', text: t('mfaEnable'), onclick: () => guard(() => mfaSetupFlow(body, () => guard(paint))) }));
      }
      body.replaceChildren(...kids);
    }
    guard(paint);
    return section(t('security'), body);
  }

  // -------------------------------------------- sessions and devices --
  /** Renders sessions/devices of a user (base = '/api/me' or admin path). */
  // forName/active: admin view of another user (pairing on their behalf).
  function accessList(base, isMe, forName, active = true) {
    const box = el('div', { class: 'stack' });
    async function paint() {
      const a = (await api('GET', `${base}/access`)).data;
      const sessKids = a.sessions.map((s) => el('div', { class: 'person' }, icon('globe'),
        el('div', { class: 'who' }, el('b', { text: shortUA(s.userAgent) + (s.current ? ` (${t('thisBrowser')})` : '') }),
          el('span', { class: 'muted small', text: `${s.ip || '—'} · ${t('lastSeen', ago(s.lastSeen))}` })),
        s.current ? null : el('button', { type: 'button', class: 'btn ghost', text: t('revoke'), onclick: () => guard(async () => {
          await api('DELETE', `${base}/sessions/${encodeURIComponent(s.id)}`); await paint();
        }) })));
      const devKids = a.devices.length ? a.devices.map((d) => el('div', { class: 'person' }, icon('phone'),
        el('div', { class: 'who' }, el('b', { text: d.name + (d.current ? ` (${t('thisDevice')})` : '') }),
          el('span', { class: 'muted small', text: `${d.lastIp || '—'} · ${t('lastSeen', ago(d.lastSeen))}${d.pairedBy ? ` · ${t('pairedBy', d.pairedBy)}` : ''}` })),
        el('button', { type: 'button', class: 'btn ghost', text: t('rename'), onclick: () => {
          const f = el('input', { type: 'text', maxlength: '40', value: d.name });
          const dlg = dialog(t('deviceName'), [f], [
            el('button', { type: 'button', class: 'btn secondary', text: t('cancel'), onclick: () => dlg.close() }),
            el('button', { type: 'button', class: 'btn', text: t('save'), onclick: () => { dlg.close(); guard(async () => {
              await api('PUT', `${base}/devices/${encodeURIComponent(d.id)}`, { name: f.value.trim() }); await paint();
            }); } })]);
          f.focus();
        } }),
        el('button', { type: 'button', class: 'btn ghost', style: { color: 'var(--danger)' }, text: t('revoke'), onclick: () => guard(async () => {
          await api('DELETE', `${base}/devices/${encodeURIComponent(d.id)}`); await paint();
        }) }))) : [el('p', { class: 'muted small', text: t('noDevices') })];
      box.replaceChildren(...[
        el('h3', { text: t('webSessions') }), el('div', { class: 'card' }, sessKids.length ? sessKids : [el('p', { class: 'muted small', text: t('noSessions') })]),
        isMe && a.sessions.length > 1 ? el('button', { type: 'button', class: 'btn secondary', text: t('signOutOthers'), onclick: () => guard(async () => {
          await api('POST', '/api/me/sessions/revoke-others'); await paint();
        }) }) : null,
        el('h3', { text: t('devicesT') }), el('div', { class: 'card' }, devKids),
        isMe || active ? el('button', { type: 'button', class: 'btn', onclick: () => pairDialog(paint, base, isMe ? null : forName) }, icon('qr'),
          isMe ? t('pairDevice') : t('pairFor', forName)) : null,
        (a.invites || []).length ? el('h3', { text: t('invites') }) : null,
        (a.invites || []).length ? el('div', { class: 'card' }, a.invites.map((v) => el('div', { class: 'person' }, icon(v.link ? 'link' : 'qr'),
          el('div', { class: 'who' }, el('b', { text: v.link ? t('inviteLink') : t('inviteQr') }),
            el('span', { class: 'muted small', text: t('inviteUntil', fmtDate(v.expiresAt)) + (v.issuedBy ? ` · ${t('pairedBy', v.issuedBy)}` : '') })),
          el('button', { type: 'button', class: 'btn ghost', style: { color: 'var(--danger)' }, text: t('cancelInvite'), onclick: () => guard(async () => {
            await api('DELETE', `${base}/pairing/${encodeURIComponent(v.id)}`); await paint();
          }) })))) : null,
      ].filter(Boolean));
    }
    guard(paint);
    return box;
  }

  /** Asks how to pair: QR code now (10 min) or a link valid 12-72 hours. */
  // base: '/api/me' or '/api/admin/users/{id}'; forName: that user's name (admin).
  function pairDialog(after, base = '/api/me', forName = null) {
    let hours = 0;
    const chips = el('div', { class: 'chips' });
    const hint = el('p', { class: 'muted small' });
    function paint() {
      chips.replaceChildren(chip(t('pairQrOpt'), hours === 0, () => { hours = 0; paint(); }),
        ...[12, 24, 48, 72].map((h) => chip(t('pairLinkOpt', h), hours === h, () => { hours = h; paint(); })));
      hint.textContent = hours ? (forName ? t('pairLinkHintFor', forName) : t('pairLinkHint')) : t('pairQrHint');
    }
    paint();
    const d = dialog(forName ? t('pairFor', forName) : t('pairHow'), [chips, hint], [
      el('button', { type: 'button', class: 'btn secondary', text: t('cancel'), onclick: () => d.close() }),
      el('button', { type: 'button', class: 'btn', text: t('pairNext'), onclick: async () => {
        d.close();
        // A code for another account (admin pages): confirm with password
        // and second factor, as the server requires.
        let auth = {};
        if (base !== '/api/me') {
          auth = await reauthDialog(forName ? t('pairFor', forName) : t('pairHow'));
          if (!auth) return;
        }
        if (hours) pairLinkDialog(hours, after, base, forName, auth); else pairQrDialog(after, base, auth);
      } }),
    ]);
  }

  async function pairLinkDialog(hours, after, base, forName, auth = {}) {
    const r = await guard(() => api('POST', `${base}/pairing`, { hours, ...auth }));
    if (!r) return;
    const p = r.data;
    const field = el('input', { type: 'text', readonly: true, value: p.link, class: 'mono', 'aria-label': t('pairLinkTitle') });
    const copyBtn = el('button', { type: 'button', class: 'btn secondary', text: t('copy'), onclick: async () => {
      try { await navigator.clipboard.writeText(p.link); toast(t('copied')); } catch { field.select(); }
    } });
    const shareBtn = navigator.share ? el('button', { type: 'button', class: 'btn secondary', text: t('share'), onclick: async () => {
      try { await navigator.share({ title: 'Hestia', url: p.link }); } catch { /* cancelled */ }
    } }) : null;
    const d = dialog(t('pairLinkTitle'), [
      el('p', { text: t('pairLinkText') }), field,
      el('div', { class: 'row' }, copyBtn, shareBtn),
      el('p', { class: 'muted small', text: t('pairLinkUntil', fmtDate(p.expiresAt)) }),
      el('p', { class: 'muted small', text: forName ? t('pairLinkHintFor', forName) : t('pairLinkHint') }),
    ], [el('button', { type: 'button', class: 'btn', text: t('pairDone'), onclick: () => d.close() })]);
    d.addEventListener('close', () => { if (after) guard(after); });
  }

  async function pairQrDialog(after, base = '/api/me', auth = {}) {
    const r = await guard(() => api('POST', `${base}/pairing`, base === '/api/me' ? undefined : { ...auth }));
    if (!r) return;
    const p = r.data;
    const left = el('p', { class: 'muted small' });
    const d = dialog(t('pairTitle'), [
      el('p', { text: t('pairText') }),
      el('img', { class: 'qr', src: p.qr, alt: 'QR', width: '240', height: '240' }),
      el('div', { class: 'kv' }, el('span', { class: 'muted', text: t('pairServer') }), el('span', { class: 'mono', text: p.server }),
        el('span', { class: 'muted', text: t('pairCode') }), el('span', { class: 'mono', text: p.code })),
      left,
    ], [el('button', { type: 'button', class: 'btn', text: t('pairDone'), onclick: () => d.close() })]);
    const end = new Date(p.expiresAt).getTime();
    const tick = () => {
      const s = Math.max(0, Math.round((end - Date.now()) / 1000));
      left.textContent = s > 0 ? t('pairExpires', `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`) : t('pairExpired');
    };
    tick();
    const iv = setInterval(tick, 1000);
    d.addEventListener('close', () => { clearInterval(iv); if (after) guard(after); });
  }

  // ------------------------------------------------------------ system --
  function renderSystem() {
    view = null;
    let sys = null;
    let pollTimer = 0;
    const settingsBox = el('div', { class: 'stack' });
    const updBox = el('div', { class: 'stack' });
    const logBox = el('pre', { class: 'log' });
    const backupBox = el('div', { class: 'stack' });
    const startedVersion = { v: null };
    // The package this page uploaded: version and digest stay fixed until it
    // is installed or replaced, so a refresh (or another admin uploading a
    // different file meanwhile) can never change what the button installs.
    let myUpload = null;

    function paintSettings() {
      const s = sys.settings || {};
      const pub = el('input', { type: 'url', id: 'sp', value: s.publicUrl || '', placeholder: 'https://hestia.example.org' });
      const repo = el('input', { type: 'url', id: 'sr', value: s.repoUrl || '', placeholder: 'https://github.com/Leproide/Hestia' });
      const mfaAll = el('input', { type: 'checkbox', role: 'switch', id: 'sm', checked: !!s.mfaRequired });
      settingsBox.replaceChildren(
        el('label', { class: 'field', for: 'sp' }, t('publicUrl'), pub, el('span', { class: 'muted small', text: t('publicUrlHint') })),
        el('label', { class: 'field', for: 'sr' }, t('repoUrl'), repo, el('span', { class: 'muted small', text: t('repoUrlHint') })),
        el('label', { class: 'perm', for: 'sm' }, el('div', { class: 'who' }, el('b', { text: t('mfaAll') }), el('div', { class: 'muted small', text: t('mfaAllHint') })),
          el('span', { class: 'switch' }, mfaAll, el('span'))),
        el('button', { type: 'button', class: 'btn', text: t('saveSettings'), onclick: () => guard(async () => {
          sys.settings = (await api('PUT', '/api/admin/settings', { publicUrl: pub.value.trim(), repoUrl: repo.value.trim(), mfaRequired: mfaAll.checked })).data;
          toast(t('saved'));
        }) }));
    }

    function stateText(st) {
      return { running: t('working'), done: t('updDone'), failed: t('updFailed'), 'rolled-back': t('updRolled') }[st.state] || '';
    }

    function paintUpdates() {
      const st = sys.status || { state: 'idle' };
      const av = st.available;
      const running = st.state === 'running' || sys.pending;
      const kids = [
        el('div', { class: 'kv' },
          el('span', { class: 'muted', text: t('installed') }), el('b', { text: `${sys.installed} · ${t('schema', sys.schema)}` }),
          el('span', { class: 'muted', text: t('available') }), el('span', { text: !av ? t('notChecked') : av.error && !av.version ? av.error
            : `${av.version}${av.newer ? '' : ` · ${t('upToDate')}`} · ${fmtDate(av.checkedAt)}` }),
          el('span', { class: 'muted', text: t('updKeys') }), el('span', { class: 'mono', text: sys.keys.length ? sys.keys.join(', ') : '—' })),
      ];
      if (!sys.keys.length) kids.push(el('p', { class: 'warn', text: t('noKey') }));
      if (!sys.helper) kids.push(el('p', { class: 'warn', text: t('noHelper') }));
      if (av && av.newer && av.error) kids.push(el('p', { class: 'warn', text: av.error }));
      if (av && av.newer && av.notes) kids.push(el('pre', { class: 'notes', text: av.notes }));
      if (st.state !== 'idle' && st.action) {
        kids.push(el('div', { class: 'stack', style: { gap: '6px' } },
          el('div', { class: 'row' }, el('b', { text: `${t('statusLabel')}: ${stateText(st)}` }), el('span', { class: 'muted small grow', text: st.step || '' })),
          el('div', { class: 'progress' }, el('div', { style: { width: `${st.progress || 0}%` } })),
          st.error ? el('p', { class: 'warn', text: st.error }) : null));
      }
      const file = el('input', { type: 'file', accept: '.zip,application/zip', class: 'hidden', onchange: async () => {
        const f = file.files && file.files[0];
        file.value = '';
        if (!f) return;
        await guard(async () => {
          const r = await api('POST', '/api/admin/update/upload', f);
          myUpload = Object.freeze({ version: r.data.version, sha256: r.data.sha256 });
          await refresh();
        });
      } });
      const actions = el('div', { class: 'row wrap' },
        el('button', { type: 'button', class: 'btn secondary', disabled: running || !sys.helper, onclick: () => guard(async () => {
          await api('POST', '/api/admin/update/check'); await refresh();
        }) }, icon('refresh'), t('checkNow')),
        av && av.newer && av.asset ? el('button', { type: 'button', class: 'btn', disabled: running || !sys.keys.length, onclick: () => install('remote', av.version) },
          icon('download'), t('installUpdate', av.version)) : null,
        el('button', { type: 'button', class: 'btn secondary', disabled: running || !sys.keys.length, onclick: () => file.click() }, icon('upload'), t('uploadPkg')),
        myUpload ? el('button', { type: 'button', class: 'btn', disabled: running, onclick: () => install('upload') },
          t('installUploaded', myUpload.version)) : null,
        file);
      kids.push(actions);
      updBox.replaceChildren(...kids);
      logBox.textContent = (sys.log || []).join('\n');
      logBox.scrollTop = logBox.scrollHeight;
    }

    // remote: the version shown on the button is the only one the helper
    // will install (a release published meanwhile needs a new confirmation).
    async function install(source, version) {
      const a = await reauthDialog();
      if (!a) return;
      await guard(async () => {
        await api('POST', '/api/admin/update/install', { source, sha256: source === 'upload' ? myUpload.sha256 : undefined, version: source === 'remote' ? version : undefined, ...a });
        if (source === 'upload') myUpload = null;
        startedVersion.v = sys.installed;
        await refresh();
      });
    }

    function paintBackup() {
      const ap1 = passwordInput('bp1', 'new-password');
      const ap2 = passwordInput('bp2', 'new-password');
      const ip = passwordInput('bi', 'off');
      const file = el('input', { type: 'file', id: 'bf', accept: '.hbk,application/octet-stream' });
      const busy = sys.pending || (sys.status && sys.status.state === 'running');
      backupBox.replaceChildren(
        el('p', { class: 'muted', style: { margin: 0 }, text: t('exportText') }),
        el('label', { class: 'field', for: 'bp1' }, t('archivePw'), ap1.wrap),
        el('label', { class: 'field', for: 'bp2' }, t('archivePw2'), ap2.wrap),
        el('button', { type: 'button', class: 'btn', onclick: async () => {
          if (ap1.input.value.length < 12) { toast(t('eArchiveShort')); return; }
          if (ap1.input.value !== ap2.input.value) { toast(t('pwMismatch')); return; }
          const a = await reauthDialog();
          if (!a) return;
          await guard(async () => {
            const res = await fetch('/api/admin/backup/export', { method: 'POST', credentials: 'same-origin',
              headers: { 'X-Hestia': '1', 'Content-Type': 'application/json' },
              body: JSON.stringify({ ...a, archivePassword: ap1.input.value }) });
            if (!res.ok) {
              let code = `http_${res.status}`;
              try { code = (await res.json()).error || code; } catch { /* binary */ }
              throw new ApiError(code, res.status);
            }
            const cd = res.headers.get('Content-Disposition') || '';
            const m = /filename="([^"]+)"/.exec(cd);
            saveBlob(await res.blob(), m ? m[1] : 'hestia-backup.hbk');
            ap1.input.value = ''; ap2.input.value = '';
          });
        } }, icon('download'), t('exportBtn')),
        el('hr'),
        el('p', { class: 'muted', style: { margin: 0 }, text: t('importText') }),
        el('label', { class: 'field', for: 'bf' }, t('archiveFile'), file),
        el('label', { class: 'field', for: 'bi' }, t('archivePw').replace(/ \(.*\)$/, ''), ip.wrap),
        el('button', { type: 'button', class: 'btn danger', disabled: busy, onclick: () => {
          const f = file.files && file.files[0];
          if (!f || !ip.input.value) { toast(t('archiveFile')); return; }
          confirmDialog(t('importQ'), t('importBtn'), async () => {
            const a = await reauthDialog();
            if (!a) return;
            await guard(async () => {
              const fd = new FormData();
              fd.append('password', a.password);
              fd.append('code', a.code);
              fd.append('archivePassword', ip.input.value);
              fd.append('file', f);
              const res = await fetch('/api/admin/backup/import', { method: 'POST', credentials: 'same-origin', headers: { 'X-Hestia': '1' }, body: fd });
              const out = await res.json().catch(() => ({}));
              if (!res.ok) throw new ApiError(out.error || `http_${res.status}`, res.status);
              ip.input.value = '';
              startedVersion.v = sys.installed;
              await refresh();
            });
          });
        } }, icon('upload'), t('importBtn')));
    }

    async function refresh() {
      try {
        sys = (await api('GET', '/api/admin/system')).data;
      } catch (e) {
        // During an update or import the service restarts: keep polling.
        if (e instanceof ApiError && (e.code === 'network' || e.status === 502 || e.status === 503 || e.status === 504)) {
          updBox.replaceChildren(el('p', { class: 'warn', text: t('reloadSoon') }));
          schedule(3000);
          return;
        }
        if (e instanceof ApiError && e.code === 'unauthorized') { endSession(); go('#/login'); return; }
        throw e;
      }
      if (startedVersion.v && sys.installed !== startedVersion.v) { location.reload(); return; }
      if (myUpload && (!sys.upload || sys.uploadSha256 !== myUpload.sha256)) {
        // Installed, removed or replaced by another upload: choose again.
        if (sys.upload) toast(t('eUploadChanged'));
        myUpload = null;
      }
      paintUpdates();
      const st = sys.status || {};
      if (sys.pending || st.state === 'running') schedule(2000);
      else if (startedVersion.v) { startedVersion.v = null; paintBackup(); }
    }
    function schedule(ms) {
      clearTimeout(pollTimer);
      pollTimer = setTimeout(() => { if (location.hash === '#/system') guard(refresh); }, ms);
    }

    shell('system',
      el('h1', { text: t('system') }),
      section(t('serverSettings'), settingsBox),
      section(t('updates'), updBox, el('details', {}, el('summary', { text: t('log') }), logBox)),
      section(t('backup'), backupBox));
    guard(async () => { await refresh(); paintSettings(); paintBackup(); });
  }

  // ---------------------------------------------------------- live sync --
  // Long-poll /api/changes while the page is visible; on any change the
  // current view refetches its data (ETags keep unchanged data cheap).
  let syncAbort = null;
  async function syncLoop() {
    if (syncAbort) return;
    const ctrl = new AbortController();
    syncAbort = ctrl;
    let since = null;
    while (!ctrl.signal.aborted) {
      const started = Date.now();
      let rev;
      try {
        if (!S.me || S.me.pending || S.me.mustChangePassword) { await sleep(1000, ctrl.signal); continue; }
        const q = since === null ? '' : `?since=${since}`;
        const res = await fetch(`/api/changes${q}`, { credentials: 'same-origin', headers: { 'X-Hestia': '1' }, signal: ctrl.signal });
        if (!res.ok) throw new Error(String(res.status));
        rev = (await res.json()).rev;
      } catch (e) {
        if (ctrl.signal.aborted) break;
        await sleep(10000, ctrl.signal);
        continue;
      }
      // First answer = new baseline: refresh too, so nothing saved between the
      // page load and the baseline is missed.
      if ((since === null || rev !== since) && view && view.update && !S.dragging && !document.querySelector('dialog[open]')) {
        try { await view.update(); } catch { /* next round */ }
      }
      const unchanged = since !== null && rev === since;
      since = rev;
      if (unchanged && Date.now() - started < 2000) await sleep(5000, ctrl.signal);
    }
  }
  function sleep(ms, signal) {
    return new Promise((res) => {
      const id = setTimeout(res, ms);
      signal && signal.addEventListener('abort', () => { clearTimeout(id); res(); }, { once: true });
    });
  }
  function stopSync() { if (syncAbort) { syncAbort.abort(); syncAbort = null; } }
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) stopSync();
    else { syncLoop(); if (view && view.update) guard(() => view.update()); }
  });

  // --------------------------------------------------------------- boot --
  pickLang();
  applyTheme();
  route();
  syncLoop();
})();
