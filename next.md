# Prossimi task di Trama

## Completati

- Commenti sul diff. In **Diff** si possono annotare righe e blocchi. In **Comments** si gestiscono le bozze e lo stato di risoluzione. **Request changes** salva il feedback nella cronologia del task.
- Task paralleli nello stesso repository (task 9). Ogni task ha il proprio worktree, commit di partenza e stato di review. **Tasks** permette di passare tra attività e review e segnala le sovrapposizioni di file.
- Ripristino dei task (task 2). I worktree, il diff, le bozze, i commenti inviati, il loro stato e i risultati dei test vengono conservati alla chiusura. I task interrotti possono essere ripresi esplicitamente. Se il worktree è stato rimosso o modificato, Trama mostra lo stato recuperabile.
- Profili di verifica per progetto (task 1). In **Overview** e **Tests** si configurano e riordinano i controlli, con i comandi rilevati come suggerimento iniziale. Si può eseguire il profilo completo o un singolo controllo e abilitare l'esecuzione automatica per le nuove revisioni. Gli esiti con durata e log restano associati al diff verificato.

Resta da verificare manualmente il flusso nell’interfaccia macOS con **Demo**. Configurare il profilo, attivare i controlli automatici per alcuni comandi, aprire due task, aggiungere commenti su riga e blocco, inviarne uno ed eseguire un controllo singolo. Chiudere e riaprire Trama e verificare che le review, le bozze, i commenti e gli esiti siano disponibili senza duplicare le verifiche automatiche. Accettare o scartare i task separatamente. I controlli automatici coprono questi flussi del backend.

## Miglioramenti alla review

### 3. Confronto tra revisioni

Conservare uno snapshot di ogni revisione entrata in review. Nel tab **Diff**, permettere di confrontare la proposta sia con il branch di partenza sia con una revisione precedente. Dopo **Request changes**, offrire il confronto con l’ultima proposta come scorciatoia.

**Criteri di accettazione**

- Dopo due richieste di modifica, il revisore può confrontare la proposta corrente con ciascuna delle due versioni precedenti.
- La vista identifica chiaramente le versioni confrontate e mostra correttamente aggiunte, rimozioni e file tornati alla versione di partenza.
- I commenti esistenti mantengono il riferimento alla revisione originale anche quando cambia il confronto visualizzato.

### 4. Preview prima e dopo

Preparare due preview dalla base del task e dalla proposta corrente, usando le ricette di build già supportate. Per il web, mostrare affiancate la stessa pagina con dimensioni desktop o mobile. Per macOS, offrire un avvio distinto per ciascuna build.

**Criteri di accettazione**

- La preview identifica la base e la revisione proposta. Per il web, cambiare percorso o dimensione applica la stessa scelta a entrambe.
- Un errore di build viene attribuito alla versione interessata. Si può comunque aprire l’altra preview se è disponibile.
- Una nuova revisione sostituisce la preview della proposta e può riusare quella della base, se ancora valida. La chiusura libera i processi e gli artefatti temporanei.

### 5. Accettazione selettiva

Nel diff, consentire di scegliere file interi o singoli blocchi da includere nel branch finale. Prima di **Accept to branch**, mostrare il diff risultante e offrire la verifica della selezione.

**Criteri di accettazione**

- Il branch contiene esattamente il diff confermato, anche quando si sceglie un solo blocco fra più modifiche nello stesso file.
- I file binari si possono selezionare per intero. Se alcuni blocchi scelti non si applicano insieme, Trama indica dove la selezione va corretta e conserva la proposta originale.
- Una verifica sull’intera proposta vale per la selezione solo se il contenuto è identico. Il checkout principale conserva i propri file durante l’accettazione.

### 6. Stato della pull request dentro Trama

Dopo **Create PR**, registrare il collegamento tra task, commit e pull request GitHub. Nella scheda del task mostrare lo stato della PR e della CI, le review ricevute, le richieste di modifica e l’eventuale merge.

**Criteri di accettazione**

- Dopo aver riaperto il progetto, la scheda ritrova la PR e offre un link diretto a GitHub.
- Si può aggiornare lo stato esplicitamente. La CI viene associata al commit corrente della PR, anche dopo un nuovo push.
- In caso di connessione assente o autenticazione scaduta, la scheda conserva l’ultimo stato noto e mostra quando è stato aggiornato.

### 7. Risoluzione dei conflitti di merge

Estendere il controllo di merge già presente con una vista a tre versioni per ogni file in conflitto. Mostrare base comune, branch di destinazione e proposta. Consentire di scegliere una versione, combinare le modifiche o editare il risultato in un checkout temporaneo.

**Criteri di accettazione**

- Se il branch di destinazione è avanzato, Trama elenca i file in conflitto e permette di rivedere il risultato completo prima dell’integrazione.
- Annullare la risoluzione lascia integri il branch di destinazione e quello della proposta. Dopo la risoluzione si possono rieseguire i controlli sul risultato.
- Se il branch di destinazione cambia di nuovo prima del merge, Trama ripete il controllo rispetto al nuovo commit e chiede una nuova conferma del risultato.

## Gestione di più task

### 8. Coda dei task

Permettere di preparare task con obiettivo, agente, skill e criteri di accettazione mentre il repository ha già un task aperto. Consentire di riordinare, modificare o rimuovere i task in attesa. Offrire una dipendenza esplicita dal merge di una proposta precedente.

**Criteri di accettazione**

- La coda sopravvive alla riapertura dell’app. L’avvio avviene solo per i task abilitati dall’utente e quando il repository soddisfa i requisiti del flusso corrente.
- Dato un task B che dipende dal merge di A, B parte una sola volta e usa il commit di partenza che include A. Se A viene scartato, B resta in attesa con un motivo visibile.
- I task con dipendenze vengono avviati nella sequenza configurata. I task indipendenti possono continuare a partire in parallelo.

### 10. Creazione di un task da una issue GitHub

In **New task**, accettare il link a una issue e preparare una bozza modificabile con titolo, descrizione e criteri di accettazione ricavati dal contenuto. Conservare il riferimento alla issue per inserirlo nella bozza della pull request.

**Criteri di accettazione**

- L’utente può rivedere la bozza, correggere i criteri e scegliere agente e skill prima dell’avvio.
- Se il link non è valido o l’issue è inaccessibile, l’utente può continuare dalla stessa schermata compilando il task a mano.
- La bozza della PR include un riferimento verificabile alla issue. L’utente può modificarlo prima della pubblicazione.

### 11. Dashboard multiprogetto e notifiche macOS

Aggiungere una vista con i task in esecuzione, le proposte da rivedere e i controlli falliti nei progetti aperti. Consentire di arrivare alla scheda del task con un clic. Offrire notifiche macOS per le proposte pronte e per i controlli falliti.

**Criteri di accettazione**

- Con due repository aperti, la dashboard mostra progetto, stato e azione pertinente per ogni task. Aprire un elemento porta direttamente al task corretto.
- Una notifica arriva una sola volta per evento. Selezionarla apre la review o il risultato del controllo corrispondente.
- La dashboard resta pienamente utilizzabile quando le notifiche sono disabilitate.
