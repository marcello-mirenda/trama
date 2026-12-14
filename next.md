# Prossimi task di Trama

I commenti sul diff sono stati implementati. In **Diff** si possono annotare righe e blocchi. In **Comments** si gestiscono le bozze e si chiudono i commenti inviati. **Request changes** salva il feedback nella cronologia del task. Le bozze e lo stato di risoluzione durano per la sessione dell’app.

Resta da verificare il flusso nell’app macOS con **Demo**. Aggiungere un commento su una riga e uno su un blocco, chiudere e riaprire la scheda del task, inviare le bozze, poi risolvere e riaprire un commento nella revisione successiva. Controllare che la cronologia riporti il percorso e il riferimento alla riga o al blocco. La build e i controlli automatici sono già passati.

## Priorità alta

### 1. Profili di verifica per progetto

In **Tests**, permettere di salvare un profilo con i comandi di test, lint e build del progetto. Ogni controllo mostra stato, durata e log. Quando una nuova revisione entra in review, eseguire il profilo se l’utente ha attivato la verifica automatica. Riutilizzare l’associazione già presente tra esito e revisione.

**Criteri di accettazione**

- Il profilo resta disponibile dopo la riapertura del progetto. Si può eseguire tutto il profilo oppure un singolo controllo.
- Ogni nuova revisione fa partire al massimo una verifica automatica. Riaprire la scheda della stessa revisione lascia disponibili gli esiti esistenti.
- Se il diff cambia durante la verifica, gli esiti rimangono associati alla revisione che è stata testata. Un controllo fallito ha un log consultabile e può essere rieseguito.

### 2. Ripristino dei task dopo una chiusura o un crash

Salvare le informazioni necessarie per ritrovare il worktree e ricostruire la review. Conservare revisioni, diff, feedback e risultati dei controlli, incluse le bozze dei commenti e il loro stato di risoluzione. Se il processo dell’agente è stato interrotto, riaprire il task con le modifiche già disponibili e offrire una scelta esplicita per riprendere il lavoro.

**Criteri di accettazione**

- Chiudere e riaprire Trama con una proposta in review ripristina lo stesso task, il diff e le bozze. Gli esiti vengono mostrati come correnti solo quando corrispondono alla revisione ripristinata.
- Dopo una chiusura imprevista, una seconda riapertura ritrova lo stesso task senza creare un altro worktree. Se il worktree è stato rimosso o modificato fuori da Trama, la schermata spiega cosa è recuperabile.
- Scartare o accettare una proposta rimuove le risorse temporanee del task concluso. Il checkout principale resta utilizzabile durante il ripristino.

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
- Il primo rilascio gestisce i task in sequenza nello stesso repository. L’esecuzione contemporanea è il task successivo.

### 9. Task paralleli nello stesso repository

Consentire più task aperti con worktree e commit di partenza distinti. Adattare la schermata **Tasks** per passare tra attività e review senza perdere il contesto. Segnalare le proposte che modificano gli stessi file.

**Criteri di accettazione**

- Due task nello stesso repository possono raggiungere la review separatamente. Test, preview, feedback e comandi **Stop** e **Discard** agiscono sul task selezionato.
- La vista segnala le sovrapposizioni di file. Se il primo task viene integrato, il secondo passa attraverso il controllo di merge sul nuovo branch di destinazione.
- La pulizia di un worktree lascia disponibili il checkout principale e i worktree degli altri task. Implementare dopo il ripristino dei task.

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
