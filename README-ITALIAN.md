# Hestia

**Liste condivise per famiglie e piccoli gruppi** — spesa, ordini da asporto, serata pizza, cose da fare — su un server che gestisci tu. Tutti vedono la stessa lista in tempo reale, spuntano gli elementi dal telefono o dal browser, e ogni lista la vede solo chi scegli tu.

Hestia è un piccolo server Go (solo libreria standard) con interfaccia web integrata, più un'app Android. Il nome viene da *Hestia*, la dea greca del focolare.

Documentazione in inglese: [README.md](README.md). Storico delle versioni: [CHANGELOG.md](CHANGELOG.md).

| Interfaccia web (schermata, dati di prova) | App Android (**Mockup**, stessa lista) |
|---|---|
| ![Interfaccia web con la lista condivisa "Weekly groceries": una nota, elementi da fare e completati](docs/images/web-list.png) | ![Mockup dell'app Android con la stessa lista "Weekly groceries"](docs/images/android-list-mockup.png) |

![Home dell'interfaccia web: liste preferite e condivise con avanzamento e membri](docs/images/web-lists.png)

*Le schermate web sono catture reali con dati di prova. L'immagine Android è un **mockup** fedele all'interfaccia dell'app: quando è stato scritto questo README non era disponibile un emulatore.*

## Funzionalità

- Liste con checkbox e note, riordino trascinando, preferiti, aggiornamenti in tempo reale.
- Visibilità di ogni lista scelta dal proprietario; permessi per utente (creare, condividere, eliminare liste altrui).
- Utenze create dall'amministratore (nessuna registrazione pubblica); avatar e colori; tema chiaro/scuro; italiano e inglese.
- **Verifica in due passaggi** (TOTP) per l'interfaccia web, con codici di recupero e obbligo facoltativo per tutti.
- **Associazione dell'app** con un QR code monouso: il telefono non salva mai una password e si può revocare in qualsiasi momento.
- **Aggiornamenti dal web** con pacchetti firmati, backup automatico, migrazione dei dati e rollback automatico.
- **Esportazione/importazione cifrata** dell'intera istanza, per ripristinare o spostare il server.
- **Installer** per Debian/Ubuntu/Raspberry Pi OS e Fedora/RHEL (systemd + nginx).

## Avvio rapido (server nuovo)

Requisiti: systemd, amd64/arm64/armv7, un nome DNS che punta al server, porte 80/443 raggiungibili (Let's Encrypt) oppure un certificato tuo, `openssl`, `unzip`.

1. **Scarica** dalla pagina dei rilasci `hestia-X.Y.Z.zip` e la chiave pubblica di chi pubblica, `update.pub` (procurati la chiave da un canale di cui ti fidi, non solo dalla stessa pagina).
2. **Verifica lo ZIP prima di eseguire qualsiasi cosa al suo interno** (solo strumenti di sistema, bash):
   ```bash
   mkdir -p hv && unzip -o -q hestia-X.Y.Z.zip manifest.json manifest.sig -d hv
   grep -v '^#' update.pub | awk '{print $2}' | base64 -d > hv/key.raw
   ( printf '\x30\x2a\x30\x05\x06\x03\x2b\x65\x70\x03\x21\x00'; cat hv/key.raw ) | openssl pkey -pubin -inform DER -out hv/pub.pem
   sed -nE 's/.*"sig":"([^"]+)".*/\1/p' hv/manifest.sig | base64 -d > hv/sig
   openssl pkeyutl -verify -pubin -inkey hv/pub.pem -rawin -in hv/manifest.json -sigfile hv/sig   # "Signature Verified Successfully"
   ```
   Il manifest firmato contiene lo SHA-256 di ogni file; l'installer ricontrolla firma e hash con `openssl` e `sha256sum` prima di eseguire qualsiasi binario del pacchetto.
3. **Installa** (da root):
   ```bash
   unzip hestia-X.Y.Z.zip -d hestia && cd hestia
   sudo bash install.sh --domain lists.example.org --email tu@example.org --pubkey /percorso/update.pub
   ```
   Installa i pacchetti mancanti (nginx, certbot, curl) dopo averlo chiesto, aggiunge il proprio sito nginx accanto a quelli esistenti (un file esistente con lo stesso nome non creato da Hestia non viene mai sovrascritto), ottiene il certificato, crea l'utente di sistema dedicato `hestia`, poi chiede il **primo amministratore** e mostra il **QR code della verifica in due passaggi nel terminale**; il codice dell'app di autenticazione viene verificato prima di proseguire, poi compaiono i codici di recupero. A richiesta stampa un QR code per associare l'app. Prima di dichiarare l'installazione riuscita controlla la versione esatta sull'endpoint di salute locale e il virtual host HTTPS tramite nginx con l'SNI corretto.
   - `--tls custom --cert FILE --key FILE`: certificato tuo (vengono controllati coppia, scadenza e nome host).
   - `--restore backup.hbk`: ripristina un archivio esportato invece di creare l'amministratore.
   - `--repo-url https://github.com/PROPRIETARIO/Hestia`: attiva il controllo giornaliero degli aggiornamenti.
   - Interrotto? Rilancialo: i passi completati vengono saltati. `--repair` riapplica la configurazione di sistema di un server già installato.
4. Apri `https://lists.example.org`, accedi, poi **Impostazioni → Sessioni e dispositivi → Associa un'app** e inquadra il QR code con l'app.

## Chiave di firma (per chi pubblica i pacchetti)

La chiave di aggiornamento è una coppia Ed25519: `update.key` è **privata** (firma i pacchetti; tienila offline e non metterla mai nel repository), `update.pub` è **pubblica** (va sui server come `/etc/hestia/update.pub`; il web non può mai modificarla).

```bash
# Linux (asset del rilascio) — oppure compilalo: cd server && go build ./cmd/hestia-sign
chmod +x hestia-sign-linux-amd64
./hestia-sign-linux-amd64 keygen -dir ~/hestia-keys          # crea update.key (0600) + update.pub, non sovrascrive mai
./hestia-sign-linux-amd64 id -pub ~/hestia-keys/update.pub   # impronta pubblica da pubblicare accanto alla chiave
```
Windows: `hestia-sign-windows-amd64.exe keygen -dir C:\hestia-keys` (limita tu i permessi della cartella). Altre architetture: `cd server && GOOS=linux GOARCH=arm64 go build ./cmd/hestia-sign`.

Pubblicazione:
- **GitHub Actions**: imposta il secret `HESTIA_UPDATE_KEY` (contenuto di `update.key`), la variabile `HESTIA_UPDATE_PUB` (contenuto di `update.pub`) e i secret di firma Android elencati in cima a `.github/workflows/build.yml`; aggiorna `Version` in `server/internal/version/version.go` e fai push del tag `vX.Y.Z`. Pull request e push normali eseguono solo i test, senza alcun secret. Un tag fallisce se manca un secret di firma; pacchetto e APK vengono verificati prima di pubblicare un elenco esplicito di file.
- **A mano** (Linux, Go ≥ 1.24): `scripts/build-package.sh --key ~/hestia-keys/update.key`, poi carica `dist/hestia-X.Y.Z.zip` in *Sistema → Aggiornamenti*.

Se perdi `update.key`: genera una nuova coppia e sostituisci `/etc/hestia/update.pub` su ogni server via SSH.

## Aggiornamento

*Admin → Sistema → Aggiornamenti*: controlla il repository (se configurato) o carica un pacchetto, poi conferma con password e secondo fattore. Il caricamento è legato al suo SHA-256: un file sostituito dopo la conferma viene rifiutato. L'helper root verifica la firma, passa il controllo al nuovo binario, ferma il servizio, fa un backup (dati, master key, configurazione, binario, unit, sito nginx), installa, migra i dati attraverso tutti gli schemi intermedi, allinea unit e nginx (`nginx -t` prima del reload), avvia e controlla che `/api/health` riporti la nuova versione. Qualsiasi errore ripristina il backup e riavvia la versione precedente; un crash o una mancanza di corrente a metà vengono annullati al riavvio successivo, e il servizio non parte finché quel ripristino non è riuscito. Una transazione che non si riesce ad annullare blocca gli aggiornamenti successivi finché non viene risolta. Le versioni vanno solo avanti (la stessa versione viene rifiutata).

## Backup, ripristino e migrazione

- *Sistema → Backup e migrazione → Esporta*: un file `hestia-backup-<data>-v<versione>.hbk`, cifrato con una password a tua scelta (AES-256-GCM, PBKDF2-SHA256 a 600.000 iterazioni). Contiene utenti, permessi, liste, foto, impostazioni, secondi fattori (con la master key) e app associate; non l'integrazione della macchina (dominio, TLS, nginx).
- *Importa*: l'archivio viene decifrato, autenticato fino all'ultimo byte e validato (struttura e invarianti, ad esempio "almeno un amministratore attivo") prima di sostituire qualsiasi cosa; poi backup, sostituzione, migrazione, riavvio e rollback automatico in caso di errore.
- Server nuovo: `bash install.sh --domain NUOVO --restore backup.hbk`. Da riga di comando: `hestia-server export --out FILE`, `hestia-server import --archive FILE [--force]` (servizio fermo; i dati esistenti restano in una copia leggibile solo da root e tornano automaticamente se l'import fallisce).

## Ripristino

- Password dell'admin persa, oppure telefono *e* codici di recupero persi (servizio fermo): `systemctl stop hestia; runuser -u hestia -- hestia-server reset-password NOME; systemctl start hestia` (azzera anche la 2FA e le sessioni web).
- Problemi dell'helper di aggiornamento: `journalctl -u hestia-updater`, `/var/lib/hestia-updater/update.log`, backup in `/var/lib/hestia-updater/backups/` (solo root).
- Riapplicare unit e sito nginx: `bash install.sh --repair` oppure `hestia-server system apply --start`.
- Aggiornare un'installazione 1.x (una volta sola): `bash install.sh --adopt --domain NOME --pubkey update.pub` (transazione con rollback; le app vanno associate di nuovo).

## App Android

Al primo avvio: *Scansiona QR code*, oppure *Inserisci server e codice a mano* (il campo del server parte vuoto: scrivi il tuo indirizzo). La credenziale è cifrata con una chiave dell'Android Keystore; solo HTTPS. *Esci* scollega il telefono; se il server non è raggiungibile l'app lo dice e il dispositivo va revocato dal web. Compilazione su Windows: `.\scripts\build-android.ps1 -DebugBuild`. Toolchain: AGP 9.5.0, Gradle 9.6.1, compilatore Kotlin/Compose 2.2.10, Compose BOM 2026.09.00, play-services-code-scanner 16.1.0; minSdk 26, targetSdk 36.

## Limiti noti

- L'installer autentica il pacchetto con `openssl`, ma si trova a sua volta nel pacchetto: verifica prima lo ZIP (passo 2).
- Lo scanner QR richiede i Google Play services; senza, usa l'inserimento manuale.
- Il controllo aggiornamenti legge i rilasci pubblici di GitHub/Gitea/Forgejo (senza token: un repository privato non si può controllare; carica i pacchetti a mano).
- Un solo processo server e un file dati JSON: pensato per famiglie e piccoli gruppi (dati fino a 32 MiB, 200 utenti).
- L'helper di aggiornamento gira come root e scarica dall'URL del repository configurato via HTTPS; installa solo pacchetti firmati.

## Audit

**Revisione di Claude Opus 5.5** (Anthropic), 27/11/2026, sui sorgenti della versione 2.0.1 pubblicati in questo repository (metadati del repository e hash del commit non erano disponibili al revisore). Una revisione esterna precedente, fornita dal proprietario e indicata come GPT‑6.2 Astra, ha prodotto rilievi verificati in modo indipendente sul codice prima di essere corretti; l'identità di quel revisore non è stata confermabile dai metadati della sessione.

Controlli effettivamente svolti: verifica puntuale di ogni rilievo (confermato, parziale o smentito) con test di regressione; `go vet`; intera suite di test Go e race detector su API e store; test end-to-end con binari reali del server e systemd simulato (aggiornamento, aggiornamento fallito con rollback, aggiornamento interrotto, ripristino fallito, pacchetto vincolato all'hash, import con l'utente di servizio reale, adozione di una 1.x e adozione fallita); QR code decodificati con OpenCV; test di manomissione e troncamento degli archivi; installer eseguito in una root di prova (installazione nuova, rifiuto per firma o checksum, ripristino); flussi dell'interfaccia web in Chrome headless.

Non svolti: esecuzione su una VM reale con systemd e nginx, Let's Encrypt reale, build e test Android, esecuzione dei test compilati per Windows, penetration test. È una revisione, non una certificazione: nessuna garanzia di sicurezza assoluta.

## Configurazione

`/etc/hestia/hestia.env` (le chiavi mancanti le aggiunge `system apply`; i valori esistenti non vengono mai sovrascritti): `HESTIA_LISTEN` (127.0.0.1:8095), `HESTIA_DATA`, `HESTIA_TRUST_PROXY` (true dietro l'nginx locale), `HESTIA_SESSION_DAYS` (90), `HESTIA_REQUIRE_HTTPS` (true).

## API

Tutte le rotte sono sotto `/api`; elenco completo nel [README in inglese](README.md#api-overview). Le app inviano `Authorization: Bearer hsd_…`, il web usa il cookie di sessione e `X-Hestia: 1` sulle scritture.

## Licenza

GPL-3.0. Vedi [LICENSE](LICENSE).

## Autore

[Leproide](https://github.com/Leproide)
