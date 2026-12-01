<p align="center"><img src="docs/hestia-icon.png" alt="Hestia" width="128"></p>

# Hestia

**Liste condivise per famiglie e piccoli gruppi** (spesa, ordini da asporto, serata pizza, cose da fare) su un server che gestisci tu. Tutti vedono la stessa lista in tempo reale, spuntano gli elementi dal telefono o dal browser, e ogni lista la vede solo chi scegli tu.

Hestia è un piccolo server Go con interfaccia web integrata, più un'app Android. Il nome viene da *Hestia*, la dea greca del focolare.

🇬🇧 English documentation: [README.md](README.md) · Storico delle versioni: [CHANGELOG.md](CHANGELOG.md)

![Interfaccia web di Hestia: la lista condivisa "Spesa della settimana" con una nota, elementi da fare e completati](docs/screenshots/it/list.png)

*Le schermate usano il tema scuro e dati di prova; è disponibile anche il tema chiaro. Le immagini Android sono mockup dell'interfaccia dell'app. QR code e codici sono oscurati.*

## In breve

- **Due temi**: chiaro e scuro, automatici secondo il dispositivo oppure scelti in *Impostazioni → Tema* (web e Android).
- **Due lingue**: italiano e inglese. Il web segue la lingua del browser e si cambia in *Impostazioni → Lingua*; l'app Android segue la lingua del telefono e, da Android 13, si può impostare per singola app nelle impostazioni di sistema.
- Liste con checkbox e note, riordino trascinando, preferiti, aggiornamenti in tempo reale. Due persone che modificano la stessa voce non si sovrascrivono mai a vicenda senza saperlo: compaiono entrambe le versioni e scegli tu (vedi [Modifiche contemporanee](#modifiche-contemporanee)).
- Visibilità di ogni lista scelta dal proprietario; permessi per utente (creare, condividere, eliminare liste altrui).
- Utenze create dall'amministratore (nessuna registrazione pubblica); avatar e colori.
- **Verifica in due passaggi** (TOTP) per il web, con codici di recupero e obbligo facoltativo per tutti.
- **Associazione dell'app** con un QR code monouso (10 minuti) o con un link valido 12, 24, 48 o 72 ore che apre l'app con tutto già compilato (comodo sullo stesso telefono); l'admin può crearli anche per gli altri utenti (confermando con la propria password), per configurare il telefono di un familiare: il telefono non salva mai una password e si può revocare in qualsiasi momento.
- **Aggiornamenti dal web**: pacchetti firmati, backup automatico, migrazione dei dati e rollback automatico; di default i nuovi rilasci vengono controllati ogni giorno su [github.com/Leproide/Hestia](https://github.com/Leproide/Hestia) e installati solo quando un admin conferma, esattamente la versione confermata. L'app Android si aggiorna dopo il suo server.
- **Esportazione/importazione cifrata** dell'intera istanza, per ripristinare o spostare il server; un ripristino non riporta mai in vita sessioni o inviti revocati dopo l'esportazione.
- **Installer guidato** per Debian/Ubuntu/Raspberry Pi OS e Fedora/RHEL (systemd + nginx, Let's Encrypt); il pacchetto viene verificato prima che qualsiasi suo contenuto venga eseguito.

## Installazione

Serve: un server Linux con systemd (amd64, arm64 o armv7; va bene un Raspberry Pi), un nome DNS che punta al server (es. `liste.example.org`), porte 80 e 443 aperte verso Internet.

```bash
curl -fsSLO https://github.com/Leproide/Hestia/releases/latest/download/get-hestia.sh
sudo bash get-hestia.sh
```

Fine. Lo script scarica l'ultimo rilascio, **ne verifica la firma** con la chiave dell'autore contenuta nello script (prima di eseguire qualsiasi cosa del pacchetto), poi chiede, in italiano o in inglese (a scelta all'inizio):

1. l'indirizzo del server (nome DNS);
2. il certificato: gratuito e automatico (Let's Encrypt, e-mail facoltativa) oppure file tuoi;
3. installazione nuova o ripristino di un backup;
4. se controllare ogni giorno gli aggiornamenti;
5. l'**amministratore**: nome utente, nome, password, poi il **QR code della verifica in due passaggi nel terminale** da inquadrare con un'app di autenticazione (Aegis, 2FAS, Google/Microsoft Authenticator…) e i codici di recupero da conservare.

Prima della verifica della firma l'archivio viene solo letto, mai estratto con `unzip`: i soli file normali con nomi sicuri vengono copiati uno alla volta con l'utente senza privilegi `nobody` (con limiti su dimensione e numero di file); link, file speciali e percorsi fuori dal pacchetto vengono rifiutati. `nobody` e `runuser` sono presenti di serie sui sistemi supportati; se mancano lo script si ferma.

Installa ciò che manca (nginx, certbot), aggiunge il proprio sito nginx accanto a quelli esistenti, crea il certificato e un utente di sistema dedicato, avvia il servizio e controlla che risponda davvero in HTTPS. Poi apri `https://tuo-dominio`, accedi e associa il telefono (*Impostazioni → Sessioni e dispositivi → Associa un'app*).

<details><summary>Altri modi di installare e opzioni</summary>

- **Dallo ZIP**: scarica `hestia-X.Y.Z.zip` dai [rilasci](https://github.com/Leproide/Hestia/releases), `unzip hestia-X.Y.Z.zip -d hestia && sudo bash hestia/install.sh`. L'installer verifica il pacchetto con la chiave contenuta nel pacchetto stesso e la fissa per gli aggiornamenti futuri (fiducia al primo uso); l'impronta viene stampata e deve essere `a86429cf9943be8e` (è anche nelle note del rilascio).
- **Verifica rigorosa**: procurati `update.pub` da un canale di cui ti fidi e passa `--pubkey update.pub` (a `get-hestia.sh` o a `install.sh`).
- **Senza domande**: `sudo bash get-hestia.sh --domain liste.example.org --email tu@example.org --yes` (l'amministratore viene comunque creato in modo interattivo).
- `--tls custom --cert FILE --key FILE` certificato tuo (vengono controllati coppia, scadenza e nome host) · `--restore backup.hbk` ripristina un'esportazione · `--lang it` domande in italiano · `--no-update-check` nessun controllo giornaliero · `--repo-url URL` un altro repository dei rilasci · `--repair` riapplica unit e sito nginx · `--adopt` aggiornamento una tantum di un'installazione 1.x. Elenco completo: `bash install.sh --help`.
- Interrotto? Rilancialo: i passi completati vengono saltati.

Verifica manuale di uno ZIP con i soli strumenti di sistema:
```bash
mkdir -p hv && unzip -o -q hestia-X.Y.Z.zip manifest.json manifest.sig -d hv
grep -v '^#' update.pub | awk '{print $2}' | base64 -d > hv/key.raw
( printf '\x30\x2a\x30\x05\x06\x03\x2b\x65\x70\x03\x21\x00'; cat hv/key.raw ) | openssl pkey -pubin -inform DER -out hv/pub.pem
sed -nE 's/.*"sig":"([^"]+)".*/\1/p' hv/manifest.sig | base64 -d > hv/sig
openssl pkeyutl -verify -pubin -inkey hv/pub.pem -rawin -in hv/manifest.json -sigfile hv/sig   # "Signature Verified Successfully"
```
</details>

## Associare l'app

Il telefono non riceve mai una password: viene associato una volta con un codice monouso e ottiene una credenziale propria, revocabile in qualsiasi momento. In *Impostazioni → Sessioni e dispositivi → Associa un'app* scegli come:

- **QR code (10 minuti)**: compare a schermo e lo inquadri con l'app (*Scansiona QR code*). Ideale quando il web è aperto su un computer.
- **Link (12, 24, 48 o 72 ore)**: un link come `https://tuo-server/pair#v=1&c=…` da aprire sul telefono o da mandarti. La pagina apre l'app con server e codice già compilati e devi solo confermare. Utile quando web e app sono sullo stesso telefono, dove un QR a schermo non si può inquadrare. Se l'app non è installata, la pagina porta al download.
- **A mano**: nell'app, *Inserisci server e codice a mano* con l'indirizzo del server e il codice mostrati nella finestra.

L'amministratore può fare lo stesso per un altro utente da *Utenti → (utente) → Sessioni e dispositivi → Associa un'app per …*, per esempio per configurare il telefono di un familiare, dopo aver confermato con la propria password (e il secondo fattore). Il telefono viene associato all'account di quell'utente, con i suoi permessi, e compare nella sua lista con l'indicazione dell'amministratore che l'ha associato. Il reset della password o del secondo fattore di un utente annulla i suoi codici e link in sospeso.

![Pagina utente di Marta vista dall'amministratore: pulsante Associa un'app per Marta e il suo link di associazione in sospeso con Annulla](docs/screenshots/it/pairing-admin.png)

Ogni codice vale una volta. Codici e link in sospeso sono elencati in *Codici di associazione in sospeso* e si possono annullare. Nel link il codice sta dopo il `#`: il browser non manda mai quella parte al server, quindi non finisce nei log del web server. Finché non viene usato o non scade, chi ha il link può associare un telefono a quell'account: mandalo solo alla persona a cui è destinato.

| Scegli QR code o link | Il link da aprire o inviare | Aperto sul telefono |
|---|---|---|
| ![Finestra di associazione: QR code per 10 minuti o link valido 12, 24, 48 o 72 ore](docs/screenshots/it/pairing-choose.png) | ![Finestra del link di associazione con pulsante Copia, scadenza e avviso (codice oscurato)](docs/screenshots/it/pairing-link.png) | <img src="docs/screenshots/it/invite-page.png" alt="Pagina di associazione su telefono: Apri nell'app, link per il download, server e codice (oscurato)" width="220"> |

## Modifiche contemporanee

Quando apri una voce per modificarla, Hestia ricorda il testo da cui sei partito. Se qualcun altro la modifica prima che tu salvi, il tuo salvataggio non viene applicato: vedi affiancate la versione attuale e la tua e scegli se tenere l'attuale, rimettere mano alla tua (la bozza resta) o salvare comunque la tua. Salvare esattamente il testo già presente funziona e basta, e spuntare una checkbox non viene mai bloccato da chi ne sta modificando il testo.

| Web | App Android (Mockup) |
|---|---|
| ![Modificata nel frattempo: versione attuale e la tua versione, con Tieni l'attuale, Modifica la mia e Salva la mia](docs/screenshots/it/conflict.png) | <img src="docs/screenshots/it/android-conflict-mockup.png" alt="Mockup della stessa scelta nell'app Android" width="260"> |

Le app precedenti alla 2.0.11 non partecipano a questo controllo: le loro modifiche sovrascrivono il testo, come prima. Dalla 2.0.12, anche l'app collegata a un server più vecchio salva in questo modo.

## Schermate

| **Liste** | **Accesso** |
|---|---|
| ![Home con liste preferite e condivise, avanzamento e membri](docs/screenshots/it/lists.png) | ![Pagina di accesso](docs/screenshots/it/login.png) |
| **Utenti (admin)** | **Nuovo utente** |
| ![Pagina Utenti: account, ruoli e permessi](docs/screenshots/it/users.png) | ![Modulo nuovo utente: colore avatar, nome, nome utente, password generata, ruolo e permessi](docs/screenshots/it/user-new.png) |
| **Associazione dell'app** | **Verifica in due passaggi** |
| ![Finestra di associazione con QR code oscurato, indirizzo del server e codice monouso](docs/screenshots/it/pairing.png) | ![Attivazione 2FA: QR code oscurato, chiave manuale e campo di verifica](docs/screenshots/it/two-factor.png) |
| **Sistema e aggiornamenti** | **Impostazioni** |
| ![Pagina Sistema: indirizzo pubblico, repository dei rilasci, versione installata, chiave fidata, pulsanti di aggiornamento](docs/screenshots/it/system.png) | ![Impostazioni: account, foto, tema, lingua, sicurezza](docs/screenshots/it/settings.png) |

| **Browser del telefono** | **App Android (Mockup)** | **Android, primo avvio (Mockup)** |
|---|---|---|
| <img src="docs/screenshots/it/phone-browser.png" alt="Interfaccia web su telefono" width="260"> | <img src="docs/screenshots/it/android-list-mockup.png" alt="Mockup dell'app Android con una lista condivisa" width="260"> | <img src="docs/screenshots/it/android-pair-mockup.png" alt="Mockup della schermata di associazione Android: scansiona QR code o inserisci server e codice" width="260"> |

## App Android

Scarica `hestia-android-X.Y.Z.apk` dai [rilasci](https://github.com/Leproide/Hestia/releases) e aprilo sul telefono (consenti l'installazione di app da quella fonte quando richiesto). Al primo avvio: associala con un QR code, un link di associazione o a mano (vedi [Associare l'app](#associare-lapp)); il campo del server parte vuoto. La credenziale è cifrata con una chiave dell'Android Keystore; solo HTTPS. **Aggiornamenti**: l'app segue il suo server. A ogni apertura chiede al tuo server Hestia che versione ha; se il server è più recente, propone di installare l'APK corrispondente, scaricato dal rilascio GitHub del progetto. Quindi i telefoni si aggiornano dopo il server, mai prima, e aprire l'app non interroga le API di GitHub (niente limiti di richieste, nessun servizio esterno contattato finché non c'è qualcosa da scaricare). *Non ora* rimanda il promemoria al giorno dopo (*Impostazioni → Aggiornamenti dell'app*, disattivabile; *Controlla ora* controlla subito). Il file scaricato viene controllato con lo `SHA256SUMS` del rilascio, l'utente conferma sempre e Android lo accetta solo se è firmato con la stessa chiave dell'app installata. La prima volta Android chiede di consentire a Hestia di installare app. Gli APK scaricati vengono cancellati appena passati all'installer di sistema (o se il download fallisce), e un aggiornamento scaricato mentre il telefono veniva associato a un altro server non viene installato. *Esci* scollega il telefono; se il server non è raggiungibile l'app lo dice e il dispositivo va revocato dal web.

Compilazione su Windows: `.\scripts\build-android.ps1 -DebugBuild`. Toolchain: AGP 9.5.0, Gradle 9.6.1, compilatore Kotlin/Compose 2.2.10, Compose BOM 2026.09.00, play-services-code-scanner 16.1.0; minSdk 26, targetSdk 36.

## Aggiornamento

*Admin → Sistema → Aggiornamenti*: il server controlla ogni giorno [github.com/Leproide/Hestia](https://github.com/Leproide/Hestia) (il repository si cambia nella stessa pagina) oppure carichi un pacchetto; non viene installato nulla finché un admin non conferma con password e secondo fattore. Sono accettati solo pacchetti firmati con la chiave fissata all'installazione (`/etc/hestia/update.pub`, mai modificabile dal web); un pacchetto caricato è legato al suo SHA-256, un rilascio alla versione mostrata sul pulsante: se nel frattempo ne esce uno più nuovo non viene installato nulla e la pagina chiede di confermare di nuovo. L'helper root passa il controllo al nuovo binario, ferma il servizio, fa un backup (dati, master key, configurazione, binario, unit, sito nginx), installa, migra i dati, allinea unit e nginx (`nginx -t` prima del reload), avvia e controlla la nuova versione. Qualsiasi errore ripristina il backup e la versione precedente (il backup viene letto per intero prima di rimuovere qualsiasi cosa); un crash o una mancanza di corrente a metà vengono annullati al riavvio successivo, e il servizio non parte finché quel ripristino non è riuscito. Le versioni vanno solo avanti. A fine aggiornamento la pagina mostra da sola la nuova versione. In `/var/lib/hestia-updater/backups/` restano gli ultimi cinque backup degli aggiornamenti e le ultime cinque copie pre-import.

## Backup, ripristino e migrazione

- *Sistema → Backup e migrazione → Esporta*: un file `hestia-backup-<data>-v<versione>.hbk`, cifrato con una password a tua scelta (AES-256-GCM, PBKDF2-SHA256 a 600.000 iterazioni). Contiene utenti, permessi, liste, foto, impostazioni, secondi fattori (con la master key) e app associate; non l'integrazione della macchina (dominio, TLS, nginx).
- *Importa*: l'archivio viene decifrato, autenticato fino all'ultimo byte e validato prima di sostituire qualsiasi cosa (struttura; almeno un amministratore attivo; nomi utente e hash delle password accettati dal login; una master key che apre i secondi fattori; una dimensione che il server riesce a salvare); poi backup, sostituzione, migrazione, riavvio e rollback automatico in caso di errore. Le sessioni del browser e i codici di associazione in sospeso presenti nell'archivio non vengono ripristinati (sul web si rientra con le credenziali; le app associate continuano a funzionare), così ciò che è stato revocato dopo l'esportazione resta revocato.
- Server nuovo: alla domanda 3 dell'installer indica il file di backup (oppure `--restore backup.hbk`). Da riga di comando: `hestia-server export --out FILE`, `hestia-server import --archive FILE [--force]` (servizio fermo; i dati esistenti restano in una copia leggibile solo da root, riletta per intero, e tornano automaticamente se l'import fallisce).

## Ripristino

- Password dell'admin persa, oppure telefono *e* codici di recupero persi (servizio fermo): `systemctl stop hestia; runuser -u hestia -- hestia-server reset-password NOME; systemctl start hestia` (azzera anche la 2FA, le sessioni web e i codici e link di associazione in sospeso; le app associate restano).
- Problemi dell'helper di aggiornamento: `journalctl -u hestia-updater`, `/var/lib/hestia-updater/update.log`, backup in `/var/lib/hestia-updater/backups/` (solo root).
- Riapplicare unit e sito nginx: `sudo bash install.sh --repair` oppure `hestia-server system apply --start`.

## Pubblicare i rilasci (manutentore)

GitHub Actions parte solo quando fai push di un tag di versione (i normali push non avviano nulla): esegue i test, poi produce il rilascio **firmato**: pacchetto server per amd64/arm64/armv7, `get-hestia.sh` con chiave e versione incorporate, APK firmato, strumenti `hestia-sign`, `SHA256SUMS`; l'impronta della chiave viene aggiunta alle note del rilascio.

Configurazione una tantum:
1. Chiave di firma, su una macchina fidata (esempio Linux; Windows: `hestia-sign-windows-amd64.exe keygen -dir C:\hestia-keys`, poi limita i permessi della cartella):
   ```bash
   cd server && go build -o hestia-sign ./cmd/hestia-sign     # oppure l'asset del rilascio hestia-sign-linux-amd64
   ./hestia-sign keygen -dir ~/hestia-keys     # update.key (privata, 0600, mai sovrascritta) + update.pub
   ./hestia-sign id -pub ~/hestia-keys/update.pub
   ```
   Tieni `update.key` offline e fuori dal repository. Se la perdi, genera una nuova coppia e sostituisci `/etc/hestia/update.pub` su ogni server via SSH.
2. Nel repository, *Settings → Secrets and variables → Actions*: secret `HESTIA_UPDATE_KEY` = contenuto di `update.key`; **variabile** `HESTIA_UPDATE_PUB` = contenuto di `update.pub`; secret di firma Android `HESTIA_KEYSTORE_BASE64` (`base64 -w0 release.jks`), `HESTIA_KEYSTORE_PASSWORD`, `HESTIA_KEY_ALIAS`, `HESTIA_KEY_PASSWORD`.
3. `android/release-cert.sha256`: SHA-256 del certificato che firma l'APK (esadecimale minuscolo, senza due punti; lo mostra `keytool -list -v -keystore release.jks -alias hestia`). La CI rifiuta un APK firmato con altro, perché le app installate ne rifiuterebbero gli aggiornamenti.

A ogni rilascio: aggiorna `Version` in `server/internal/version/version.go` e `versionCode`/`versionName` in `android/app/build.gradle.kts`, fai commit, poi `git tag -s vX.Y.Z` e `git push origin vX.Y.Z`. Un tag fallisce se manca un secret, se non corrisponde alla versione del server o di Android, o se l'APK prodotto ha un altro nome di pacchetto, un'altra versione o un altro certificato di firma. In alternativa a mano: `scripts/build-package.sh --key update.key --pub update.pub` (Linux, Go ≥ 1.24).

I server installati da un rilascio usano come sorgente predefinita degli aggiornamenti il repository da cui il rilascio è stato compilato (`--repo` di `build-package.sh`, impostato dalla CI a questo repository GitHub).

## Limiti noti

- L'autenticità della prima installazione dipende dalla fonte del download (GitHub via HTTPS) o da una chiave ottenuta separatamente (`--pubkey`); da lì in poi ogni aggiornamento deve essere firmato con la chiave fissata.
- Lo scanner QR richiede i Google Play services; senza, usa l'inserimento manuale.
- Con IPv6 disattivato nel kernel il sito nginx di Hestia ascolta solo in IPv4; altri siti con righe `listen [::]:...` (compreso il sito predefinito di nginx) impediscono a nginx di partire e vanno corretti a mano (l'installer avvisa).
- Le app Android precedenti alla 2.0.11, e qualsiasi altro client che non invia `expectedText`, modificano il testo delle voci senza il controllo delle modifiche contemporanee.
- Il controllo aggiornamenti legge i rilasci pubblici di GitHub/Gitea/Forgejo (senza token: un repository privato non si può controllare; carica i pacchetti a mano).
- Un solo processo server e un file dati JSON: pensato per famiglie e piccoli gruppi (dati fino a 32 MiB, 200 utenti).
- L'helper di aggiornamento gira come root e scarica dal repository configurato via HTTPS; installa solo pacchetti firmati.

## Audit

Il codice è stato sottoposto a revisione incrociata da GPT‑6.2 Astra e Claude Opus 5.5 (novembre 2026, versione 2.0.1). I rilievi sono stati corretti e coperti da test di regressione.

A dicembre 2026 sono seguite tre ulteriori revisioni di sicurezza da parte di GPT, sulle versioni 2.0.9 e 2.0.10 (installer e verifica dei pacchetti, rollback degli aggiornamenti e ripristino al boot, conservazione dei backup, import e ripristino, associazione e recupero degli account, aggiornamenti Android, pipeline di rilascio). Ogni rilievo confermato è stato corretto nelle versioni 2.0.10 e 2.0.11 ed è coperto da test di regressione; i dettagli sono nel [changelog](CHANGELOG.md).

Sono revisioni del codice, non una certificazione di sicurezza.

## Configurazione

`/etc/hestia/hestia.env` (le chiavi mancanti le aggiunge `system apply`; i valori esistenti non vengono mai sovrascritti): `HESTIA_LISTEN` (127.0.0.1:8095), `HESTIA_DATA`, `HESTIA_TRUST_PROXY` (true dietro l'nginx locale), `HESTIA_SESSION_DAYS` (90), `HESTIA_REQUIRE_HTTPS` (true).

## API

Tutte le rotte sono sotto `/api`. Le app inviano `Authorization: Bearer hsd_…`, il web usa il cookie di sessione e `X-Hestia: 1` sulle scritture. I corpi sono JSON; gli errori sono `{"error":"codice"}`. Le rotte *solo web* rifiutano le credenziali dei dispositivi; quelle *admin* richiedono un amministratore. `GET /lists` e `GET /lists/{id}` inviano un `ETag` e rispondono `304` a `If-None-Match`.

**Sessione e associazione**

| Metodo | Percorso | Note |
|---|---|---|
| GET | `/health` | senza autenticazione: `{"status":"ok"}` (la versione solo alle chiamate locali) |
| POST | `/login` | solo web: `{username,password,web:true}` → cookie, oppure `{mfaRequired,ticket}` |
| POST | `/login/mfa` | `{ticket,code}` (TOTP o codice di recupero) → cookie |
| POST | `/pair` | `{code,name,platform}` → `{token,deviceId,user}` |
| POST | `/logout` | web: chiude la sessione; app: scollega il dispositivo |
| GET | `/version` | `{version}` del server; l'app Android lo usa per i suoi aggiornamenti |

**Utente corrente**

| Metodo | Percorso | Note |
|---|---|---|
| GET | `/me` | utente corrente (+ `mfaSetupRequired`, `client`) |
| PUT | `/me` | `{displayName?,color?}` |
| POST | `/me/password` | `{current,new}` |
| PUT/DELETE | `/me/avatar` | corpo `image/jpeg` (max 512 KB, da 16 a 1024 px) / rimuove |
| POST | `/me/list-order` | `{listIds}`: ordine delle liste per questo utente |
| GET | `/me/mfa` | stato della verifica in due passaggi |
| POST | `/me/mfa/setup`, `/me/mfa/enable` | solo web: avvia l'attivazione (QR, chiave) / `{code}` → codici di recupero |
| POST | `/me/mfa/disable`, `/me/mfa/recovery` | solo web: `{password,code}` |
| GET | `/me/access` | sessioni, dispositivi e codici di associazione in sospeso |
| DELETE | `/me/sessions/{id}` | solo web: chiude una sessione del browser |
| POST | `/me/sessions/revoke-others` | solo web: chiude tutte le altre sessioni del browser |
| PUT/DELETE | `/me/devices/{id}` | `{name}` rinomina / revoca un'app associata |
| POST | `/me/pairing` | solo web: nuovo codice di associazione + QR; con `{"hours": 12\|24\|48\|72}` restituisce invece un link di associazione |
| DELETE | `/me/pairing/{id}` | solo web: annulla un codice o un link in sospeso |

**Utenti, liste ed elementi**

| Metodo | Percorso | Note |
|---|---|---|
| GET | `/users` | elenco per la condivisione (admin e utenti che possono condividere) |
| GET | `/users/{id}/avatar` | `image/jpeg`, con `ETag` |
| GET | `/changes?since={rev}` | long poll (fino a 25 s) → `{rev}` quando qualcosa cambia |
| GET/POST | `/lists` | liste visibili all'utente / `{name,color,visibleTo?}` |
| GET/PUT/DELETE | `/lists/{id}` | una lista con i suoi elementi / `{name?,color?,visibleTo?}` / elimina |
| PUT | `/lists/{id}/favorite` | `{favorite}` |
| POST | `/lists/{id}/items` | `{kind:"check"\|"note",text}` |
| PUT/DELETE | `/lists/{id}/items/{itemId}` | `{text?,expectedText?,done?}` / elimina. Con `expectedText` (il testo mostrato all'apertura dell'editor) una modifica fatta nel frattempo da altri viene rifiutata con `409 item_text_conflict` e `currentText`, senza applicare nulla; salvare il testo già presente riesce. Senza (client vecchi) il testo viene sovrascritto, senza protezione |
| POST | `/lists/{id}/order` | `{itemIds}` |
| POST | `/lists/{id}/clear-done` | rimuove gli elementi completati |

**Amministrazione** (admin)

| Metodo | Percorso | Note |
|---|---|---|
| GET/POST | `/admin/users` | elenco / crea `{username,password,displayName?,color?,isAdmin?,active?,canCreate?,canShare?,canDeleteOthers?,mustChangePassword?,mfaRequired?}` |
| PUT/DELETE | `/admin/users/{id}` | stessi campi, tutti facoltativi / elimina |
| PUT/DELETE | `/admin/users/{id}/avatar` | come `/me/avatar` |
| GET | `/admin/users/{id}/access` | sessioni, dispositivi e codici in sospeso di un utente |
| DELETE | `/admin/users/{id}/sessions/{sid}` | chiude una sessione |
| PUT/DELETE | `/admin/users/{id}/devices/{did}` | rinomina / revoca un dispositivo |
| POST | `/admin/users/{id}/pairing` | solo web: codice o link (`hours`) per un altro utente, con `{password,code}` dell'admin |
| DELETE | `/admin/users/{id}/pairing/{pid}` | solo web: lo annulla |
| POST | `/admin/users/{id}/mfa/reset` | solo web: rimuove la verifica in due passaggi di un utente |
| GET/PUT | `/admin/settings` | `{publicUrl,repoUrl,mfaRequired}` (PUT solo web) |
| GET | `/admin/system` | solo web: versioni, chiavi, stato dell'helper di aggiornamento, log |
| POST | `/admin/update/check`, `/admin/update/upload`, `/admin/update/install` | solo web: controllo / caricamento di un pacchetto / `{source,password,code}` |
| POST | `/admin/backup/export`, `/admin/backup/import` | solo web: `{password,code,archivePassword}` / multipart (stessi campi + `file`) |

## Licenza

GPL-3.0. Vedi [LICENSE](LICENSE).

## Autore

[Leproide](https://github.com/Leproide)
