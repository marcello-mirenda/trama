# Trama

Trama è un’app macOS per seguire il lavoro su un repository Git locale. La panoramica raccoglie le informazioni sul progetto e lo storico dei task. Ogni task parte da un obiettivo e può produrre una proposta da rivedere e integrare nel ramo di partenza.

Da **Repository → File del progetto** puoi aprire l’editor per file UTF-8 fino a 2 MiB. L’editor conserva il testo in caso di conflitto con una modifica su disco. Un task può usare Codex per produrre una proposta in un worktree temporaneo. Trama mostra l’attività e il diff per file e permette di accettare o scartare l’intera proposta.

## Avvio in sviluppo

Servono macOS 14 o successivo, gli strumenti da riga di comando Apple con Swift 5.9 o successivo, Git e Go 1.25 o successivo. Lo script assembla un bundle locale per l’architettura della macchina.

```sh
./scripts/build-app.sh
open build/Trama.app
```

In Trama usa **Apri progetto** (⌘O) e scegli una cartella all’interno di un repository Git. La prima apertura genera `Analisi.md` a partire da README, struttura, manifest e convenzioni di test rilevate localmente. Le aperture successive ricaricano il Markdown salvato. **Mostra Markdown** lo rivela nel Finder. Puoi consultare o modificare i file con **File del progetto** e salvare con ⌘S.

Per provare una proposta, apri un ramo con almeno un commit e con il repository pulito. Scegli **Nuovo task**, seleziona **Codex**, scrivi la richiesta e premi **Avvia task**. Puoi seguire l’attività e interrompere l’agente conservando le modifiche già prodotte per la revisione. Nella scheda **Test** puoi eseguire un comando nella copia di lavoro temporanea e consultare esito e log. **Accetta su branch** crea un commit revisionato su un branch locale `trama/<id>` usando il nome e l’email configurati in Git. **Scarta proposta** rimuove il worktree.

In **Repository** trovi il log dei commit del ramo aperto e i branch dei task, compresi quelli già integrati. Seleziona un branch o un commit per vedere subito il diff nel pannello accanto. Nello stesso pannello puoi copiare l’hash, ripristinare un branch della coda cancellato fuori dall’app e avviare il merge quando il ramo di destinazione è aperto e pulito. Se il ramo è avanzato dopo l’avvio del task, Trama verifica il merge a tre vie prima di aggiornare la copia di lavoro. In caso di conflitti, le modifiche restano sul branch di proposta. [Git merge-tree](https://git-scm.com/docs/git-merge-tree).

Trama usa la CLI Codex installata, inclusa quella distribuita con l’app ChatGPT per macOS. Usa `codex login` se la CLI richiede l’accesso. `TRAMA_CODEX_PATH` permette di indicare il percorso assoluto di un’altra CLI. Codex lavora con il sandbox `workspace-write`, senza accesso di rete per i comandi da lui avviati e senza richieste interattive di approvazione. L’agente **Dimostrativo** resta selezionabile per provare il ciclo Git localmente. [Modalità non interattiva di Codex](https://learn.chatgpt.com/docs/non-interactive-mode), [configurazione del sandbox Codex](https://learn.chatgpt.com/docs/config-file/config-reference).

La scheda **Attività** mette in evidenza i messaggi di Codex, i file aggiornati, le verifiche riconosciute e gli errori. Una voce per comando mostra lo stato e, quando disponibile, l’esito. I comandi di supporto si consultano nei gruppi espandibili. I log completi delle verifiche avviate da Trama restano nella scheda **Test**.

L’analisi e lo storico dei task sono salvati in `~/Library/Application Support/Trama/Projects/<id-progetto>/`, fuori dal repository. Lo storico conserva obiettivo, riepilogo, file coinvolti, commit e ultimo risultato di test con log. `TRAMA_DATA_DIR` permette di scegliere una radice diversa in sviluppo.

```sh
cd core
go test ./...
```

## Struttura

| Percorso | Responsabilità |
| --- | --- |
| `core/cmd/tramad` | Processo figlio, handshake e listener HTTP su `127.0.0.1` con porta effimera |
| `core/internal/api` | API JSON autenticata con un token casuale per avvio |
| `core/internal/repository` | File del progetto, worktree, diff e integrazione Git |
| `core/internal/analysis` | Prima analisi locale e riapertura del Markdown |
| `core/internal/goal` | Task, adapter Codex, agente dimostrativo, archivio e verifica |
| `macos/Sources/Trama` | App SwiftUI, documento aperto, gestione del processo e client HTTP |

L’app passa il token a `tramad` via pipe e riceve la porta da stdout. Gli endpoint del progetto sono `POST /v1/projects/open`, `GET /v1/projects/{id}` e `GET`/`PUT /v1/projects/{id}/files?path=…`. Il `PUT` richiede la versione del contenuto letto e risponde con `409` se il file è cambiato. L’albero include file regolari tracciati e file non tracciati che Git non ignora.

Il ciclo della proposta usa `GET /v1/agents`, `POST /v1/goals`, `GET /v1/goals/{id}/diff` e `POST /v1/goals/{id}/cancel`, `/verify`, `/accept` o `/discard`. La UI raccoglie gli aggiornamenti di Codex mentre il processo lavora e li archivia come attività del task. Go conserva al massimo un obiettivo aperto per repository e crea il worktree temporaneo con `HEAD` staccato. All’accettazione ricostruisce l’albero mostrato in revisione e crea atomicamente il branch e un riferimento Git al commit esatto. Le azioni per il diff e il merge sono esposte sotto `/v1/projects/{id}/proposals/{proposal}`. I test sono associati all’albero effettivamente verificato. Alla chiusura normale il servizio rimuove i worktree ancora aperti e conserva i task come interrotti. [Git worktree](https://git-scm.com/docs/git-worktree), [Git update-ref](https://git-scm.com/docs/git-update-ref).

## Analisi dell’MVP

- **Accettazione e merge sono due operazioni.** I test confrontano l’albero del branch con quello mostrato in revisione e verificano che accettare lasci intatti `HEAD` e i file del ramo aperto. Coprono anche il merge di più proposte partite dallo stesso commit e il blocco sicuro quando le modifiche sono incompatibili.
- **La timeline e la revisione hanno fonti distinte.** Gli eventi normalizzati raccontano l’attività. Il diff deriva dallo stato del worktree rispetto alla base, anche quando il provider tace o termina con errore. Un’unica transizione alla revisione con esito `completed`, `interrupted` o `failed` rende disponibili le modifiche parziali senza ambiguità. Quando entra SQLite, conviene salvare gli eventi prima di pubblicarli via SSE e assegnare un cursore monotono per poter riprendere la lettura.
- **Permessi e interruzione fanno parte del contratto degli adapter.** Codex e Claude Code documentano entrambi una modalità non interattiva e un flusso strutturato. Il worktree separa le modifiche Git dal ramo aperto. Le regole di accesso, l’avvio da un’app aperta dal Finder e la terminazione dei processi figli vanno verificati per ciascuna CLI. Il comando di verifica va legato alla proposta revisionata, così un risultato precedente non vale dopo un cambio del diff. [Codex](https://learn.chatgpt.com/docs/non-interactive-mode), [Claude Code](https://code.claude.com/docs/en/headless), [permessi di Claude Code](https://code.claude.com/docs/en/permissions).

Claude Code e la distribuzione firmata appartengono alle fasi successive.
