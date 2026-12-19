# lfq

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/lfq.svg)](https://pkg.go.dev/code.hybscloud.com/lfq)
[![Benchmarks](https://github.com/hayabusa-cloud/lfq/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/lfq/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/lfq/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/lfq)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Implémentations de files FIFO sans verrou et sans attente pour Go.

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | **Français**

## Présentation

Une file bornée permet aux producteurs et aux consommateurs de travailler à leur rythme. Avec `lfq`, quand la file est pleine, `Enqueue` renvoie `ErrWouldBlock`. Le producteur conserve la valeur et peut se consacrer à d’autres tâches avant de réessayer.

Prenons une file de deux places avec un seul producteur et un seul consommateur (SPSC). Les valeurs `1` et `2` remplissent la file. La première tentative d’insertion de `3` renvoie `ErrWouldBlock`. Une fois que le consommateur a retiré `1`, le producteur tente à nouveau d’insérer `3`.

```go
q := lfq.NewSPSC[int](2)
q.Enqueue(new(1))
q.Enqueue(new(2))

pending := 3
if err := q.Enqueue(&pending); lfq.IsWouldBlock(err) {
	fmt.Println("pending", pending)  // pending 3
	fmt.Println(q.Dequeue())         // 1 <nil>
	fmt.Println(q.Enqueue(&pending)) // <nil>
}

fmt.Println(q.Dequeue()) // 2 <nil>
fmt.Println(q.Dequeue()) // 3 <nil>
v, err := q.Dequeue()
fmt.Println(v, lfq.IsWouldBlock(err)) // 0 true
```

Le consommateur reçoit `2` puis `3`. Le dernier appel à `Dequeue` renvoie `0` et `ErrWouldBlock`. Comme `0` peut aussi être une valeur de la file, vérifiez d’abord l’erreur.

### Garanties de Progrès

- Un appel **sans attente (wait-free)** se termine en un nombre fini de pas d’exécution de l’appelant, même si tous les autres appelants sont suspendus.
- Dans une file **sans verrou (lock-free)**, tant que des appelants continuent d’exécuter des opérations sur la file, au moins un appel finit par se terminer. Un appel donné peut rester en suspens indéfiniment.

Un appel qui renvoie `ErrWouldBlock` s’est terminé sans transférer d’élément.

## Installation

Avec Go 1.27 ou une version ultérieure, exécutez la commande suivante depuis le répertoire de votre module.

```bash
go get code.hybscloud.com/lfq
```

Utilisez [Atomix Go](#compilateur) pour les compilations de production et les mesures de performances. La CI vérifie aussi le fonctionnement avec le compilateur Go standard.

## Types de files

Dans `lfq`, les deux premières lettres du nom d’une file indiquent le nombre de producteurs (`SP` pour un seul, `MP` pour plusieurs), les deux suivantes celui des consommateurs (`SC` pour un seul, `MC` pour plusieurs).

### Choisir une file

Comptez les goroutines qui appellent `Enqueue` et celles qui appellent `Dequeue`. Ces files typées permettent de retirer des éléments pendant que les producteurs continuent à en insérer. Sur chaque ligne, le constructeur renvoie un pointeur vers la file concrète et le builder fournit la même implémentation via l’interface `lfq.Queue[T]`.

| Producteurs | Consommateurs | Constructeur | Builder |
|---|---|---|---|
| Un | Un | `lfq.NewSPSC[T](n)` | `lfq.Build[T](lfq.New(n).SingleProducer().SingleConsumer())` |
| Plusieurs | Un | `lfq.NewMPSC[T](n)` | `lfq.Build[T](lfq.New(n).SingleConsumer())` |
| Un | Plusieurs | `lfq.NewSPMCSeq[T](n)` | `lfq.Build[T](lfq.New(n).SingleProducer().Compact())` |
| Plusieurs | Plusieurs | `lfq.NewMPMCSeq[T](n)` | `lfq.Build[T](lfq.New(n).Compact())` |

Pour `MPSC`, prévoyez une capacité au moins égale au nombre maximal d’appels simultanés à `Enqueue`, y compris les appels suspendus. Pour imposer une limite stricte au nombre d’éléments dans la file, utilisez `lfq.NewMPSCSeq[T](n)` ou ajoutez `Compact()` à la configuration à un seul consommateur.

Avec plusieurs consommateurs, `Compact()` sélectionne `SPMCSeq` ou `MPMCSeq` pour permettre les consultations simultanées. Les files choisies par défaut, `SPMC` et `MPMC`, exigent [une file neuve par lot](#une-file-neuve-par-lot). Les [exemples de traitement concurrent](example_concurrent_test.go) montrent comment répartir des tâches avec `SPMCSeq` et relier les étapes d’un pipeline avec `SPSC`.

### Implémentations des files

Créez un [builder](options.go) avec `b := lfq.New(n)`. Si le nom de la colonne commence par `SP`, appelez `b.SingleProducer()`. S’il se termine par `SC`, appelez `b.SingleConsumer()`. Utilisez ensuite l’expression de la ligne souhaitée. Ces méthodes de configuration, y compris `Compact()`, modifient directement `b`.

| Représentation | SPSC | MPSC | SPMC | MPMC | Builder |
|---|---|---|---|---|---|
| Typée | `SPSC[T]` | `MPSC[T]` | `SPMC[T]`† | `MPMC[T]`† | `lfq.Build[T](b)` |
| Typée avec séquence | — | `MPSCSeq[T]` | `SPMCSeq[T]` | `MPMCSeq[T]` | `lfq.Build[T](b.Compact())` |
| Indirecte | `SPSCIndirect` | `MPSCIndirect` | `SPMCIndirect`† | `MPMCIndirect` | `b.BuildIndirect()` |
| Indirecte compacte | — | `MPSCCompactIndirect` | `SPMCCompactIndirect` | `MPMCCompactIndirect` | `b.Compact().BuildIndirect()` |
| Indirecte avec séquence | — | `MPSCIndirectSeq` | `SPMCIndirectSeq` | `MPMCIndirectSeq` | Constructeur uniquement |
| Pointeurs | `SPSCPtr` | `MPSCPtr` | `SPMCPtr`† | `MPMCPtr` | `b.BuildPtr()` |
| Pointeurs avec séquence | — | `MPSCPtrSeq` | `SPMCPtrSeq` | `MPMCPtrSeq` | `b.Compact().BuildPtr()` |

† Pour partager une file marquée de ce signe, utilisez [une file neuve par lot](#une-file-neuve-par-lot) de `Cap()` éléments au maximum. Attendez la fin de tous les producteurs, appelez `Drain`, puis laissez un seul consommateur retirer les éléments.

`Compact()` laisse SPSC inchangée. Dans les autres configurations, `b.Compact().BuildIndirect()` sélectionne une file compacte qui impose des [restrictions sur les identifiants](#identifiants-et-pointeurs). Pour transmettre des identifiants `uintptr` répétés ou utilisant tous les bits dans une file à numéros de séquence, appelez directement `NewMPSCIndirectSeq`, `NewSPMCIndirectSeq` ou `NewMPMCIndirectSeq`.

## Opérations

`Enqueue` renvoie `nil` dès que la file accepte l’élément. Si l’extraction réussit, `Dequeue` renvoie l’élément suivant et `nil`. L’[interface de la file](types.go) détermine la valeur reçue par le consommateur.

| Interface | Appel du producteur | Valeur reçue par le consommateur |
|---|---|---|
| `Queue[T]` | `q.Enqueue(&v)` | Une copie de `v` par affectation |
| `QueueIndirect` | `q.Enqueue(idx)` | Un identifiant `uintptr`, par exemple un indice dans un pool |
| `QueuePtr` | `q.Enqueue(ptr)` | Le même `unsafe.Pointer` |

Les deux opérations peuvent renvoyer `lfq.ErrWouldBlock`, le même signal que `iox.ErrWouldBlock`. Si `Enqueue` le renvoie, le producteur conserve l’élément. Si `Dequeue` le renvoie, ignorez la valeur zéro et réessayez plus tard.

### Quand le prochain emplacement est encore occupé

Dans une file [`MPMCSeq[int]`](mpmc_seq.go) à deux emplacements, chaque appel réserve d’abord une position, puis publie la valeur ou libère l’emplacement. Une autre goroutine peut terminer son opération sur le deuxième emplacement pendant que le premier est encore utilisé.

| État initial | Opérations simultanées | Résultat de l’appel suivant |
|---|---|---|
| File vide | Un producteur réserve l’emplacement 0 pour `10` et se met en pause. Un autre publie `11` à l’emplacement 1. | `Dequeue` renvoie `ErrWouldBlock`. Lorsque le premier producteur publie sa valeur, le consommateur peut retirer `10` puis `11`. |
| `10`, `11` | Un consommateur réserve l’emplacement 0 et se met en pause. Un autre retire `11` et libère l’emplacement 1. | `Enqueue` renvoie `ErrWouldBlock`. Le producteur peut réessayer dès que le premier consommateur libère l’emplacement 0. |

Pendant la publication d’une valeur, `Dequeue` peut aussi renvoyer `ErrWouldBlock` sur les files MPSC par défaut et sur `MPSCSeq[T]`. Il en va de même pour `Enqueue` sur `SPMCSeq[T]` pendant la libération d’un emplacement. Une seule consultation ne suffit pas pour savoir si la production est terminée.

### Limiter le nombre de tentatives

Une boucle d’événements peut traiter d’autres tâches avant de réessayer. Un producteur synchrone peut utiliser `iox.Backoff` si le consommateur peut progresser indépendamment.

Dans `func offer(q lfq.Producer[int], item int, attempts int) bool`, la limite inclut la première tentative. Si elle vaut zéro, la fonction renvoie immédiatement `false`.

```go
var backoff iox.Backoff
for attempt := range attempts {
	if attempt > 0 {
		backoff.Wait()
	}
	if q.Enqueue(&item) == nil {
		return true
	}
}
return false
```

Si `offer` renvoie `false`, l’appelant conserve l’élément. Si vous réutilisez le même objet de temporisation pour plusieurs éléments, appelez `Reset` après chaque réussite.

### Agrégation des événements au fil de leur arrivée

Trois sources envoient chacune les relevés `1`, `2` et `3` à un seul consommateur. Chaque source attend le retour de son appel à `Enqueue` avant de lancer le suivant. `NewMPSC` arrondit la capacité demandée de trois à quatre, ce qui permet aux trois producteurs d’insérer des éléments simultanément.

```go
type Event struct {
	Source int
	Value  int
}

const sources = 3
const readings = 3

q := lfq.NewMPSC[Event](sources)
var wg sync.WaitGroup
for source := range sources {
	wg.Go(func() {
		var backoff iox.Backoff
		for i := 1; i <= readings; i++ {
			ev := Event{Source: source, Value: i}
			for lfq.IsWouldBlock(q.Enqueue(&ev)) {
				backoff.Wait()
			}
			backoff.Reset()
		}
	})
}

var backoff iox.Backoff
var totals [sources]int
var count int
for count < sources*readings {
	ev, err := q.Dequeue()
	if lfq.IsWouldBlock(err) {
		backoff.Wait()
		continue
	}
	backoff.Reset()
	totals[ev.Source] += ev.Value
	count++
}
wg.Wait()
fmt.Println(totals) // [6 6 6]
```

Seul le consommateur met à jour `totals`. Il compte neuf extractions réussies. Une interruption temporaire des arrivées laisse donc le compteur et les sommes inchangés. Un appel à `wg.Wait()` avant la première extraction risquerait de laisser les producteurs attendre indéfiniment qu’une place se libère.

Pour un flux de longueur inconnue, laissez le consommateur de `MPSC` en activité pendant qu’une autre goroutine attend la fin de tous les producteurs. Cette goroutine en avertit alors le consommateur. Dès réception du signal, le consommateur appelle `Dequeue` jusqu’à obtenir `ErrWouldBlock`. Le dernier élément a pu arriver après la consultation précédente.

### Une file neuve par lot

Pour partager une file `SPMC[T]`, `MPMC[T]`, `SPMCIndirect` ou `SPMCPtr`, partez d’une file neuve et insérez au plus `Cap()` éléments. Attendez le retour du dernier appel à `Enqueue` de chaque producteur. Appelez `Drain` **avant la première extraction**, puis laissez un seul consommateur retirer les éléments jusqu’à recevoir `ErrWouldBlock`.

L’interface `lfq.Queue[T]` que renvoie `lfq.Build[T]` ne comporte pas de méthode `Drain`. Ici, `lfq.NewMPMC[string](4)` renvoie un pointeur de type `*lfq.MPMC[string]`. Le consommateur peut donc appeler `q.Drain()` directement.

```go
q := lfq.NewMPMC[string](4)
var wg sync.WaitGroup
for id := range 3 {
	wg.Go(func() {
		msg := fmt.Sprintf("msg from producer %d", id)
		if err := q.Enqueue(&msg); err != nil {
			fmt.Println(err)
		}
	})
}

wg.Wait()
q.Drain()
for {
	msg, err := q.Dequeue()
	if lfq.IsWouldBlock(err) {
		break
	}
	fmt.Println(msg)
}
```

Les trois messages tiennent dans la file, ce qui permet à `wg.Wait()` de se terminer avant la première extraction. Leur ordre dépend de l’exécution des producteurs. `Drain` désactive le seuil d’extraction et chaque appel à `Dequeue` retire un message.

Selon le [contrat de `Drainer`](types.go), `Drain` signale simplement la fin de la production sur les files MPSC par défaut et reste sans effet sur `MPMCIndirect` et `MPMCPtr`.

## Propriété des tampons

Retirer un élément libère une place dans la file. Le consommateur peut encore utiliser les octets auxquels cet élément fait référence.

### Ce que copie la file

Quand `Enqueue(&msg)` réussit, la file copie `msg` par affectation. Le producteur peut immédiatement réaffecter la variable. Pour un slice, la copie possède sa propre longueur et sa propre capacité, mais les deux slices partagent le même tableau.

```go
q := lfq.NewSPSC[[]byte](2)
buf := []byte("go")
msg := buf
fmt.Println(q.Enqueue(&msg)) // <nil>

msg = msg[:1]
received, err := q.Dequeue()
fmt.Println(string(msg), string(received), err) // g go <nil>

received[0] = 'G'
fmt.Println(string(buf)) // Go
```

Même après avoir raccourci `msg`, `received` contient toujours deux octets. Une écriture dans `received` fait passer le contenu de `buf` de `go` à `Go`. **Attendez que le consommateur ait fini d’utiliser le tampon avant d’en écraser le contenu.** Une [seconde file](#restitution-dun-tampon-au-pool) peut signaler que le tampon est de nouveau disponible.

### Identifiants et pointeurs

Si plusieurs consommateurs interrogent la file pendant qu’un seul producteur l’alimente, utilisez `NewSPMCIndirectSeq` pour les identifiants ou `NewSPMCPtrSeq` pour les pointeurs.

- **Identifiants.** Sauf pour SPSC, `Compact().BuildIndirect()` accepte des identifiants de 63 bits, zéro compris. Avec plusieurs consommateurs, gardez les identifiants distincts tant qu’un consommateur, même suspendu, peut encore les observer.
- **Pointeurs.** Une fois le pointeur accepté, laissez l’objet au consommateur. Les files à pointeurs empaquetés stockent les bits de l’adresse. Conservez une référence typée à chaque objet Go et veillez à ce que son adresse reste stable pendant le transfert. L’[exemple de passage de pointeurs](example_test.go) fixe un tableau en mémoire avec `runtime.Pinner`.

### Restitution d’un tampon au pool

L’[exemple de gestion des tampons](example_test.go) utilise deux files d’indices. Le producteur retire un indice de `free`, remplit le tampon et place l’indice dans `ready`. Le consommateur le remet dans `free` après la dernière lecture. Le producteur et le consommateur interviennent ici à tour de rôle pour montrer à quel moment l’indice `0` redevient disponible.

```go
var pool [2][5]byte
free := lfq.NewSPSCIndirect(len(pool))
ready := lfq.NewSPSCIndirect(len(pool))
for i := range pool {
	free.Enqueue(uintptr(i))
}

for _, word := range []string{"hello", "world"} {
	idx, _ := free.Dequeue()
	copy(pool[idx][:], word)
	ready.Enqueue(idx)
}

idx, _ := ready.Dequeue()
_, err := free.Dequeue()
fmt.Println(lfq.IsWouldBlock(err)) // true
fmt.Println(string(pool[idx][:]))  // hello
free.Enqueue(idx)

reused, _ := free.Dequeue()
fmt.Println(reused) // 0
copy(pool[reused][:], "again")
ready.Enqueue(reused)

for range 2 {
	idx, _ := ready.Dequeue()
	fmt.Println(string(pool[idx][:]))
	free.Enqueue(idx)
}
```

Quand le consommateur retire de `ready` l’indice du tampon contenant `hello`, `free` reste vide. Une fois l’indice `0` restitué, le producteur peut remplacer `hello` par `again`. Les deux dernières lectures affichent `world` puis `again`.

Chaque file peut contenir tous les indices du pool. En restituant chaque indice exactement une fois par emprunt, vous garantissez une place pour chaque retour. Si le producteur et le consommateur s’exécutent en parallèle, vérifiez si l’appel a renvoyé `ErrWouldBlock` avant d’utiliser l’indice obtenu. Zéro est un indice valide.

## Capacité et algorithmes

Les constructeurs déclenchent un panic si la capacité demandée est inférieure à deux. Ils arrondissent les autres valeurs à la puissance de deux supérieure ou égale. Une demande de 1 000 donne `Cap() == 1024`. La file ne fournit pas de méthode `Len`. Le résultat de chaque opération indique si le transfert a eu lieu.

- **SPSC** utilise un tampon circulaire de Lamport (1977) de `n` emplacements pour une capacité `n`. Le producteur avance le curseur de fin après avoir écrit la valeur. Le consommateur avance le curseur de tête après avoir lu et effacé la valeur de l’emplacement typé. Chacun actualise sa copie du curseur opposé au plus une fois par appel. Les deux opérations sont sans attente. Cessez d’utiliser une file SPSC typée avant que ses curseurs de 64 bits ne reviennent à zéro par débordement.
- **Les files MPSC par défaut** réservent les positions par addition atomique (FAA). Pour `MPSC[T]`, `MPSCIndirect` et `MPSCPtr`, au plus `Cap()` appels à `Enqueue` peuvent se chevaucher, y compris les appels suspendus. Avec `P` producteurs simultanés, la file peut temporairement accepter jusqu’à `P-1` éléments supplémentaires.
- **Les tampons circulaires à FAA** occupent `2n` emplacements physiques pour toutes les files par défaut sauf SPSC. Les files typées `MPMC` et `SPMC` utilisent des marqueurs de cycle issus de la Scalable Circular Queue (SCQ, 2019) de Nikolaev.
- **Le mode compact** utilise la comparaison et l’échange (CAS) et `n` emplacements, sauf pour SPSC. La taille de chaque emplacement dépend de la valeur et des métadonnées. `Compact()` laisse SPSC inchangée.

`MPMCIndirect` et `MPMCPtr` publient ensemble la valeur et la génération de l’emplacement au moyen d’une opération CAS de 128 bits. Si un producteur est suspendu après avoir obtenu un ticket, un autre peut publier à cette position. Des producteurs simultanés peuvent dépasser la capacité nominale.

Les [modèles de files](spec/README.md) précisent les ordonnancements et les bornes vérifiés.

### Mémoire du tampon circulaire

Pour une capacité demandée de 1 000, les trois files ci-dessous renvoient la même valeur de `Cap()`, mais leurs tableaux internes occupent des volumes de mémoire différents. Ces chiffres excluent l’objet qui représente la file et le surcoût de l’allocateur.

| File | Emplacements physiques | Octets par emplacement | Taille du tableau |
|---|---|---|---|
| [`SPSC[int64]`](spsc.go) | 1 024 | 8 | 8 KiB |
| [`MPSC[int64]`](mpsc.go) | 2 048 | 72 | 144 KiB |
| [`MPSCSeq[int64]`](mpsc_seq.go) | 1 024 | 72 | 72 KiB |

`SPSC[int64]` stocke directement les valeurs. Dans les deux files MPSC, chaque emplacement contient aussi un marqueur de 8 octets et 56 octets de remplissage. Pour les autres types d’éléments, tenez compte de la taille et de l’alignement de `T`.

## Compilation et tests

### Compilateur

Le [compilateur Atomix Go](https://github.com/hayabusa-cloud/go) développe en ligne les opérations d’`atomix`. Sur Linux amd64, Linux arm64 et macOS arm64, exécutez ces commandes à la racine du dépôt `lfq` pour installer le compilateur, compiler le paquet et lancer les tests.

```bash
make install-compiler
make build
make test
```

Pour compiler à partir des sources, utilisez `make install-compiler-source`. Les deux cibles utilisent par défaut la dernière version publiée du compilateur Atomix pour Go 1.27.x. Exportez `COMPILER_TAG` pour sélectionner une version précise. La recherche des versions utilise `jq` et accepte `GH_TOKEN` pour s’authentifier auprès de GitHub. Pour compiler depuis les sources, utilisez la dernière version officielle de Go 1.27.x dans le `PATH`.

Pour une installation manuelle, téléchargez l’archive de votre plateforme depuis la [page des versions du compilateur](https://github.com/hayabusa-cloud/go/releases). Vérifiez-la à l’aide du fichier `SHA256SUMS` de la même version et placez le répertoire `go` extrait dans `$HOME/sdk/${COMPILER_TAG:-go1.27-atomix}`.

Pour compiler votre application, lancez le compilateur depuis le répertoire de votre module.

```bash
# Compiler une application qui utilise lfq
compiler="$HOME/sdk/${COMPILER_TAG:-go1.27-atomix}"
GOTOOLCHAIN=local GOROOT="$compiler" "$compiler/bin/go" build ./...
```

### Détection des courses de données

Exécutez `go test -run '^Example' -v .` pour vérifier les exemples ou `go test ./...` pour lancer toute la suite de tests. `go test -race ./...` inclut les exemples séquentiels, exclut les [exemples concurrents](example_concurrent_test.go) et ignore certains tests concurrents. Le détecteur ne voit pas toutes les opérations de synchronisation dans le code assembleur d’Atomix.

## Mesures de performance

La CI exécute `make bench-ci` sur des machines Linux amd64 et arm64 natives avec le compilateur Atomix et `GOMAXPROCS=2`. Le récapitulatif Actions donne la médiane de dix mesures pour le transfert de session et la nouvelle tentative, pour une insertion suivie d’un retrait sur chacune des quatre files indirectes par défaut, et pour `SPMCIndirectSeq` avec plusieurs consommateurs concurrents. Les artefacts contiennent les mesures brutes.

`Handoff` transmet une valeur entre deux goroutines au moyen de la file de données SPSC à quatre places utilisée par `sess` ou d’un canal Go doté d’un tampon de même capacité. Les deux utilisent `iox.Backoff` quand la file est pleine ou vide. `ns/op` inclut le temps d’attente et `waits/op` compte les attentes des deux côtés pour chaque valeur transmise.

`FullRetry` mesure dans une seule goroutine une tentative d’insertion dans une file pleine, le retrait d’une valeur et la réussite d’une nouvelle tentative d’insertion. Exécutez `make bench-session` pour les cas de session ou `make bench` pour tous les benchmarks.

Sur amd64 et arm64, ces benchmarks comparent `SPSC[uintptr]` (Go) et `SPSCIndirect` (assembleur) dans une seule goroutine. `EnqueueDequeue` mesure une insertion suivie d’un retrait. `EnqueueWithBatchDrain` donne le temps par insertion, en incluant le coût du vidage de la file toutes les 1 024 insertions. La file typée remet la case à zéro au retrait. La file indirecte conserve la valeur jusqu’à la réutilisation de la case.

```bash
make bench-ci BENCH_PATTERN='^BenchmarkSPSC(TypedGo|IndirectAsm)'
```

## Dépendances

- [code.hybscloud.com/iox](https://code.hybscloud.com/iox) — Erreurs sémantiques (`ErrWouldBlock`)
- [code.hybscloud.com/atomix](https://code.hybscloud.com/atomix) — Primitives atomiques avec ordonnancement mémoire explicite
- [code.hybscloud.com/spin](https://code.hybscloud.com/spin) — Primitives de spin

## Plateformes prises en charge

| Plateforme | Statut |
|------------|--------|
| linux/amd64, linux/arm64 (LSE2) | Production sous Linux 6.18+ |
| linux/riscv64, linux/loong64 | Compilation croisée en CI |
| darwin/amd64, darwin/arm64 | Développement. La CI exécute les tests sur darwin/arm64. |
| freebsd/amd64, freebsd/arm64 | Développement |

## Références

- Nikolaev, R. (2019). A Scalable, Portable, and Memory-Efficient Lock-Free FIFO Queue. *DISC 2019 (LIPIcs)*. https://doi.org/10.4230/LIPIcs.DISC.2019.28. Preprint: https://arxiv.org/abs/1908.04511.
- Lamport, L. (1977). Proving the Correctness of Multiprocess Programs. *IEEE Transactions on Software Engineering*, 3(2), 125–143.
- Vyukov, D. (2010). Bounded MPMC Queue. *1024cores.net*. https://1024cores.net/home/lock-free-algorithms/queues/bounded-mpmc-queue.
- Herlihy, M. (1991). Wait-Free Synchronization. *ACM Transactions on Programming Languages and Systems*, 13(1), 124–149.
- Herlihy, M., & Wing, J. M. (1990). Linearizability: A Correctness Condition for Concurrent Objects. *ACM Transactions on Programming Languages and Systems*, 12(3), 463–492.
- Michael, M. M., & Scott, M. L. (1996). Simple, Fast, and Practical Non-Blocking and Blocking Concurrent Queue Algorithms. In *Proceedings of the 15th ACM Symposium on Principles of Distributed Computing (PODC '96)*, pp. 267–275.
- Adve, S. V., & Gharachorloo, K. (1996). Shared Memory Consistency Models: A Tutorial. *IEEE Computer*, 29(12), 66–76.

## Licence

MIT — voir [LICENSE](./LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com/)
