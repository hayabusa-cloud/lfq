# lfq

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/lfq.svg)](https://pkg.go.dev/code.hybscloud.com/lfq)
[![Benchmarks](https://github.com/hayabusa-cloud/lfq/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/lfq/actions/workflows/benchmarks.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/lfq/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/lfq)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Implementaciones de colas FIFO sin bloqueo y sin espera para Go.

[English](README.md) | [简体中文](README.zh-CN.md) | **Español** | [日本語](README.ja.md) | [Français](README.fr.md)

## Descripción general

Una cola acotada permite que productores y consumidores trabajen a ritmos distintos. En `lfq`, cuando ya no queda espacio, `Enqueue` devuelve `ErrWouldBlock`. El productor conserva el valor y puede atender otras tareas antes de volver a intentarlo.

En una cola de dos posiciones con un solo productor y un solo consumidor (SPSC), los valores `1` y `2` llenan la cola. El primer intento de insertar `3` devuelve `ErrWouldBlock`. Cuando el consumidor retira el `1`, el productor vuelve a intentar insertar el `3`.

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

El consumidor recibe `2` y `3` en ese orden. La última llamada a `Dequeue` devuelve `0` y `ErrWouldBlock`. Como `0` también puede ser un valor de la cola, comprueba primero el error.

### Garantías de Progreso

- Una llamada **sin espera (wait-free)** termina tras un número finito de pasos propios, aunque todos los demás participantes se detengan.
- En una cola **sin bloqueo (lock-free)**, mientras se sigan ejecutando pasos de las operaciones de la cola, alguna llamada terminará. Una llamada concreta puede quedar pendiente indefinidamente.

Una llamada que devuelve `ErrWouldBlock` ha terminado sin transferir ningún elemento.

## Instalación

Con Go 1.27 o posterior, ejecuta el siguiente comando desde el directorio de tu módulo.

```bash
go get code.hybscloud.com/lfq
```

Usa [Atomix Go](#compilador) para las compilaciones de producción y las pruebas de rendimiento. La CI también verifica el funcionamiento con el compilador estándar de Go.

## Tipos de cola

En `lfq`, las dos primeras letras del nombre de la cola indican el número de productores (`SP` para uno, `MP` para varios) y las dos siguientes, el de consumidores (`SC` para uno, `MC` para varios).

### Cómo elegir una cola

Cuenta cuántas goroutines llaman a `Enqueue` y cuántas a `Dequeue`. Estas colas tipadas permiten extraer elementos mientras los productores siguen insertándolos. En cada fila, el constructor devuelve un puntero a la cola concreta y el builder devuelve la misma implementación a través de la interfaz `lfq.Queue[T]`.

| Productores | Consumidores | Constructor | Builder |
|---|---|---|---|
| Uno | Uno | `lfq.NewSPSC[T](n)` | `lfq.Build[T](lfq.New(n).SingleProducer().SingleConsumer())` |
| Varios | Uno | `lfq.NewMPSC[T](n)` | `lfq.Build[T](lfq.New(n).SingleConsumer())` |
| Uno | Varios | `lfq.NewSPMCSeq[T](n)` | `lfq.Build[T](lfq.New(n).SingleProducer().Compact())` |
| Varios | Varios | `lfq.NewMPMCSeq[T](n)` | `lfq.Build[T](lfq.New(n).Compact())` |

Para `MPSC`, elige una capacidad que cubra el máximo de llamadas simultáneas a `Enqueue`, incluidas las que estén en pausa. Si también necesitas un límite estricto de elementos, usa `lfq.NewMPSCSeq[T](n)` o añade `Compact()` a la configuración de un solo consumidor.

Con varios consumidores, `Compact()` selecciona `SPMCSeq` o `MPMCSeq` para que puedan consultar la cola en paralelo. Las opciones predeterminadas, `SPMC` y `MPMC`, requieren [una cola nueva por lote](#un-lote-por-cola-nueva). Los [ejemplos de concurrencia](example_concurrent_test.go) muestran cómo repartir tareas con `SPMCSeq` y conectar etapas de procesamiento con `SPSC`.

### Implementaciones de colas

Crea un [builder](options.go) con `b := lfq.New(n)`. Si la columna elegida empieza por `SP`, llama a `b.SingleProducer()`. Si termina en `SC`, llama a `b.SingleConsumer()`. A continuación, usa la expresión de la fila que te interese. Estos métodos, incluido `Compact()`, modifican el propio `b`.

| Representación | SPSC | MPSC | SPMC | MPMC | Builder |
|---|---|---|---|---|---|
| Tipada | `SPSC[T]` | `MPSC[T]` | `SPMC[T]`† | `MPMC[T]`† | `lfq.Build[T](b)` |
| Tipada con secuencia | — | `MPSCSeq[T]` | `SPMCSeq[T]` | `MPMCSeq[T]` | `lfq.Build[T](b.Compact())` |
| Indirecta | `SPSCIndirect` | `MPSCIndirect` | `SPMCIndirect`† | `MPMCIndirect` | `b.BuildIndirect()` |
| Indirecta compacta | — | `MPSCCompactIndirect` | `SPMCCompactIndirect` | `MPMCCompactIndirect` | `b.Compact().BuildIndirect()` |
| Indirecta con secuencia | — | `MPSCIndirectSeq` | `SPMCIndirectSeq` | `MPMCIndirectSeq` | Solo con constructor |
| Punteros | `SPSCPtr` | `MPSCPtr` | `SPMCPtr`† | `MPMCPtr` | `b.BuildPtr()` |
| Punteros con secuencia | — | `MPSCPtrSeq` | `SPMCPtrSeq` | `MPMCPtrSeq` | `b.Compact().BuildPtr()` |

† Al compartir una cola marcada, usa [una cola nueva por lote](#un-lote-por-cola-nueva) con un máximo de `Cap()` elementos. Espera a que terminen todos los productores, llama a `Drain` y deja que un solo consumidor retire los elementos.

`Compact()` conserva la implementación SPSC. En las demás configuraciones, `b.Compact().BuildIndirect()` selecciona una cola compacta con [restricciones sobre los identificadores](#identificadores-y-punteros). Para pasar identificadores `uintptr` repetidos o de ancho completo en una cola con números de secuencia, llama directamente a `NewMPSCIndirectSeq`, `NewSPMCIndirectSeq` o `NewMPMCIndirectSeq`.

## Operaciones

`Enqueue` devuelve `nil` cuando la cola acepta el elemento. Si la extracción tiene éxito, `Dequeue` devuelve el siguiente elemento y `nil`. La [interfaz de la cola](types.go) determina qué recibe el consumidor.

| Interfaz | Llamada del productor | Qué recibe el consumidor |
|---|---|---|
| `Queue[T]` | `q.Enqueue(&v)` | Una copia de `v` por asignación |
| `QueueIndirect` | `q.Enqueue(idx)` | Un identificador `uintptr`, por ejemplo, un índice de un pool |
| `QueuePtr` | `q.Enqueue(ptr)` | El mismo `unsafe.Pointer` |

Ambas operaciones pueden devolver `lfq.ErrWouldBlock`, la misma señal que `iox.ErrWouldBlock`. Si la devuelve `Enqueue`, el productor conserva el elemento. Si la devuelve `Dequeue`, descarta el valor cero e inténtalo de nuevo más tarde.

### Cuando la siguiente posición sigue ocupada

En una cola [`MPMCSeq[int]`](mpmc_seq.go) de dos posiciones, cada operación reserva primero una posición y después publica el valor o libera la posición. Otra goroutine puede terminar de usar la segunda posición mientras la primera sigue ocupada.

| Contenido inicial | Operaciones simultáneas | Resultado de la siguiente llamada |
|---|---|---|
| Cola vacía | Un productor reserva la posición 0 para `10` y se detiene. Otro publica `11` en la posición 1. | `Dequeue` devuelve `ErrWouldBlock`. Cuando el primer productor publica su valor, el consumidor puede extraer `10` y después `11`. |
| `10`, `11` | Un consumidor reserva la posición 0 y se detiene. Otro extrae `11` y libera la posición 1. | `Enqueue` devuelve `ErrWouldBlock`. El productor puede volver a intentarlo cuando el primer consumidor libere la posición 0. |

Mientras un productor publica un valor, `Dequeue` también puede devolver `ErrWouldBlock` en las colas MPSC predeterminadas y en `MPSCSeq[T]`. En `SPMCSeq[T]` puede ocurrir lo mismo con `Enqueue` mientras un consumidor libera una posición. Una sola consulta no basta para saber si ha terminado la producción.

### Límite de intentos

Un bucle de eventos puede atender otras tareas antes de reintentar la operación. Un productor síncrono puede usar `iox.Backoff` si el consumidor puede avanzar de forma independiente.

En `func offer(q lfq.Producer[int], item int, attempts int) bool`, el límite incluye el primer intento. Si el límite es cero, la función devuelve `false` de inmediato.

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

Si `offer` devuelve `false`, quien hizo la llamada conserva el elemento. Si reutilizas el mismo objeto de espera para varios elementos, llama a `Reset` después de cada envío correcto.

### Agregación de eventos a medida que llegan

Tres fuentes envían cada una las lecturas `1`, `2` y `3` a un único consumidor. Cada fuente mantiene a lo sumo una llamada a `Enqueue` en curso. `NewMPSC` redondea la capacidad solicitada de tres a cuatro, suficiente para que los tres productores puedan insertar elementos a la vez.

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

Solo el consumidor actualiza `totals`. Cuenta nueve extracciones correctas, por lo que una pausa en la llegada de datos deja intactos el contador y las sumas. Si llamase a `wg.Wait()` antes de la primera extracción, los productores podrían quedarse esperando a que se liberara espacio.

Si desconoces la longitud del flujo, mantén activo el consumidor de `MPSC` mientras otra goroutine espera a que terminen todos los productores. Haz que esa goroutine avise al consumidor cuando hayan terminado. Tras recibir el aviso, el consumidor llama a `Dequeue` hasta obtener `ErrWouldBlock`. El último elemento podría haber llegado después de la consulta anterior.

### Un lote por cola nueva

Para compartir `SPMC[T]`, `MPMC[T]`, `SPMCIndirect` o `SPMCPtr`, empieza con una cola nueva e inserta como máximo `Cap()` elementos. Espera a que termine la última llamada a `Enqueue` de cada productor. Llama a `Drain` **antes de la primera extracción** y deja que un único consumidor extraiga los elementos hasta recibir `ErrWouldBlock`.

La interfaz `lfq.Queue[T]` que devuelve `lfq.Build[T]` carece del método `Drain`. Aquí `lfq.NewMPMC[string](4)` devuelve un puntero de tipo `*lfq.MPMC[string]` y el consumidor puede llamar directamente a `q.Drain()`.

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

Como los tres mensajes caben en la cola, `wg.Wait()` puede terminar antes de la primera extracción. El orden depende de cómo se ejecuten los productores. `Drain` desactiva el umbral de extracción y cada llamada a `Dequeue` retira un mensaje.

Según el [contrato de `Drainer`](types.go), `Drain` solo indica el fin de la producción en las colas MPSC predeterminadas y no tiene efecto en `MPMCIndirect` ni en `MPMCPtr`.

## Propiedad de los búferes

Al retirar un elemento se libera una posición de la cola. El consumidor puede seguir usando los bytes a los que hace referencia ese elemento.

### Qué copia la cola

Cuando `Enqueue(&msg)` tiene éxito, copia `msg` por asignación. El productor puede reasignar la variable de inmediato. Si se trata de un slice, la copia tiene su propia longitud y capacidad, pero ambos slices comparten el mismo array.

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

Tras acortar `msg`, la longitud de `received` sigue siendo dos. Al escribir a través de `received`, el contenido de `buf` cambia de `go` a `Go`. **Espera a que el consumidor termine de usar el búfer antes de sobrescribirlo.** Una [segunda cola](#devolución-de-un-búfer-al-pool) permite indicar cuándo se puede reutilizar.

### Identificadores y punteros

Si varios consumidores consultan la cola mientras un solo productor inserta elementos, usa `NewSPMCIndirectSeq` para identificadores o `NewSPMCPtrSeq` para punteros.

- **Identificadores.** Salvo en SPSC, `Compact().BuildIndirect()` acepta identificadores de 63 bits, incluido el cero. Con varios consumidores, mantén los identificadores distintos mientras algún consumidor pueda observarlos, aunque esté en pausa.
- **Punteros.** Una vez aceptado el puntero, deja el objeto en manos del consumidor. Las colas de punteros con representación empaquetada almacenan los bits de la dirección. Conserva una referencia tipada a cada objeto de Go y mantén estable su dirección durante la transferencia. El [ejemplo de punteros](example_test.go) fija un array con `runtime.Pinner`.

### Devolución de un búfer al pool

El [ejemplo de gestión de búferes](example_test.go) usa dos colas de índices. El productor extrae un índice de `free`, llena el búfer y envía el índice a `ready`. El consumidor lo devuelve a `free` tras la última lectura. Aquí ambos se turnan para que puedas ver en qué momento vuelve a estar disponible el índice `0`.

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

Tras extraer de `ready` el índice de `hello`, la cola `free` sigue vacía. Cuando el consumidor devuelve el índice `0`, el productor puede sobrescribir `hello` con `again`. Las dos últimas lecturas imprimen `world` y `again`, en ese orden.

En cada cola caben todos los índices del pool. Si devuelves cada índice una sola vez por préstamo, siempre habrá espacio para devolverlo. Cuando el productor y el consumidor se ejecuten en paralelo, comprueba si recibiste `ErrWouldBlock` antes de usar el índice obtenido. El cero es un índice válido.

## Capacidad y algoritmos

Los constructores provocan un panic si la capacidad solicitada es inferior a dos. A partir de dos, redondean hacia arriba a una potencia de dos. Al solicitar una capacidad de 1000 se obtiene `Cap() == 1024`. Las colas no ofrecen un método `Len`. Comprueba el resultado de cada operación para saber si se transfirió el elemento.

- **SPSC** usa un búfer circular de Lamport (1977) con `n` posiciones para una capacidad `n`. El productor avanza el cursor de escritura tras guardar el valor. El consumidor avanza el cursor de lectura tras leer y borrar el valor de la posición tipada. Cada uno actualiza su copia del cursor opuesto como máximo una vez por llamada. Ambas operaciones tienen garantía de progreso sin espera. Retira la cola SPSC tipada antes de que sus cursores de 64 bits vuelvan a cero por desbordamiento.
- **MPSC por defecto** usa suma atómica (FAA) para reservar posiciones. En `MPSC[T]`, `MPSCIndirect` y `MPSCPtr` pueden solaparse como máximo `Cap()` llamadas a `Enqueue`, incluidas las que estén en pausa. Con `P` productores simultáneos, la cola puede aceptar temporalmente hasta `P-1` elementos adicionales.
- **Los búferes circulares con FAA** usan `2n` posiciones físicas en todas las colas predeterminadas salvo SPSC. Las colas tipadas `MPMC` y `SPMC` usan etiquetas de ciclo derivadas de la Scalable Circular Queue (SCQ, 2019) de Nikolaev.
- **El modo compacto** usa comparación e intercambio (CAS) y `n` posiciones salvo en SPSC. El tamaño de cada posición depende del valor y de los metadatos. `Compact()` no modifica SPSC.

`MPMCIndirect` y `MPMCPtr` publican el valor y la generación de la posición mediante una operación CAS de 128 bits. Si un productor se detiene tras obtener un turno, otro puede publicar en esa posición. Los productores simultáneos pueden superar la capacidad nominal.

Los [modelos de las colas](spec/README.md) detallan las intercalaciones y los límites que comprueban.

### Memoria del búfer circular

Con una capacidad solicitada de 1000, las tres colas de la tabla devuelven el mismo `Cap()`, pero sus arrays ocupan cantidades distintas de memoria. Las cifras excluyen el propio objeto de la cola y la memoria adicional que usa el asignador.

| Cola | Posiciones físicas | Bytes por posición | Tamaño del array |
|---|---|---|---|
| [`SPSC[int64]`](spsc.go) | 1024 | 8 | 8 KiB |
| [`MPSC[int64]`](mpsc.go) | 2048 | 72 | 144 KiB |
| [`MPSCSeq[int64]`](mpsc_seq.go) | 1024 | 72 | 72 KiB |

`SPSC[int64]` almacena directamente los valores. En las dos colas MPSC cada posición contiene además una etiqueta de 8 bytes y 56 bytes de relleno. Para otros tipos de elemento, ten en cuenta el tamaño y la alineación de `T`.

## Compilación y pruebas

### Compilador

El [compilador Atomix Go](https://github.com/hayabusa-cloud/go) integra en línea las operaciones de `atomix`. En Linux amd64, Linux arm64 y macOS arm64, ejecuta estos comandos desde la raíz del repositorio de `lfq` para instalar el compilador, compilar el paquete y ejecutar las pruebas.

```bash
make install-compiler
make build
make test
```

Para instalarlo desde el código fuente, usa `make install-compiler-source`. Ambos objetivos usan por defecto la última versión publicada del compilador Atomix para Go 1.27.x. Exporta `COMPILER_TAG` para seleccionar una versión concreta. La búsqueda de versiones usa `jq` y admite la autenticación en GitHub con `GH_TOKEN`. Para compilar desde las fuentes, usa la última versión oficial de Go 1.27.x en `PATH`.

Para la instalación manual, descarga el archivo de tu plataforma desde la [página de versiones del compilador](https://github.com/hayabusa-cloud/go/releases). Verifícalo con `SHA256SUMS` de la misma versión y coloca el directorio `go` extraído en `$HOME/sdk/${COMPILER_TAG:-go1.27-atomix}`.

Para compilar tu aplicación, ejecuta el compilador desde el directorio del módulo.

```bash
# Compilar una aplicación que usa lfq
compiler="$HOME/sdk/${COMPILER_TAG:-go1.27-atomix}"
GOTOOLCHAIN=local GOROOT="$compiler" "$compiler/bin/go" build ./...
```

### Detección de condiciones de carrera

Ejecuta `go test -run '^Example' -v .` para comprobar los ejemplos o `go test ./...` para ejecutar todas las pruebas. `go test -race ./...` incluye los ejemplos secuenciales, excluye los [ejemplos concurrentes](example_concurrent_test.go) y omite algunas pruebas concurrentes. El detector no observa toda la sincronización del código ensamblador de Atomix.

## Pruebas de rendimiento

La CI ejecuta `make bench-ci` en máquinas Linux amd64 y arm64 nativas con el compilador Atomix y `GOMAXPROCS=2`. El resumen de Actions muestra la mediana de diez muestras para la transferencia y el reintento de sesión, un par de operaciones de inserción y extracción en cada una de las cuatro colas indirectas predeterminadas y `SPMCIndirectSeq` con consumidores concurrentes. Los artefactos de la ejecución contienen las muestras originales.

`Handoff` transfiere un valor entre dos goroutines mediante la cola de datos SPSC de cuatro posiciones que usa `sess` o un canal de Go con búfer de la misma capacidad. Ambos usan `iox.Backoff` cuando la cola está llena o vacía. `ns/op` incluye el tiempo de espera y `waits/op` cuenta las esperas de ambos extremos por valor entregado.

`FullRetry` mide en una sola goroutine un intento fallido de insertar en una cola llena, una extracción y un nuevo intento de inserción que tiene éxito. Ejecuta `make bench-session` para medir los casos de sesión o `make bench` para ejecutar todos los benchmarks.

En amd64 y arm64, estas pruebas comparan `SPSC[uintptr]` (Go) y `SPSCIndirect` (ensamblador) en una sola goroutine. `EnqueueDequeue` mide una inserción seguida de una extracción. `EnqueueWithBatchDrain` da el tiempo por inserción e incluye el coste de vaciar la cola cada 1024 inserciones. La cola tipada pone la posición a cero al extraer el valor. La cola indirecta conserva el valor hasta que reutiliza esa posición.

```bash
make bench-ci BENCH_PATTERN='^BenchmarkSPSC(TypedGo|IndirectAsm)'
```

## Dependencias

- [code.hybscloud.com/iox](https://code.hybscloud.com/iox) — Errores semánticos (`ErrWouldBlock`)
- [code.hybscloud.com/atomix](https://code.hybscloud.com/atomix) — Primitivas atómicas con ordenamiento de memoria explícito
- [code.hybscloud.com/spin](https://code.hybscloud.com/spin) — Primitivas de spin

## Plataformas compatibles

| Plataforma | Estado |
|------------|--------|
| linux/amd64, linux/arm64 (LSE2) | Producción en Linux 6.18+ |
| linux/riscv64, linux/loong64 | Compilación cruzada en CI |
| darwin/amd64, darwin/arm64 | Desarrollo. La CI ejecuta pruebas en darwin/arm64. |
| freebsd/amd64, freebsd/arm64 | Desarrollo |

## Referencias

- Nikolaev, R. (2019). A Scalable, Portable, and Memory-Efficient Lock-Free FIFO Queue. *DISC 2019 (LIPIcs)*. https://doi.org/10.4230/LIPIcs.DISC.2019.28. Preprint: https://arxiv.org/abs/1908.04511.
- Lamport, L. (1977). Proving the Correctness of Multiprocess Programs. *IEEE Transactions on Software Engineering*, 3(2), 125–143.
- Vyukov, D. (2010). Bounded MPMC Queue. *1024cores.net*. https://1024cores.net/home/lock-free-algorithms/queues/bounded-mpmc-queue.
- Herlihy, M. (1991). Wait-Free Synchronization. *ACM Transactions on Programming Languages and Systems*, 13(1), 124–149.
- Herlihy, M., & Wing, J. M. (1990). Linearizability: A Correctness Condition for Concurrent Objects. *ACM Transactions on Programming Languages and Systems*, 12(3), 463–492.
- Michael, M. M., & Scott, M. L. (1996). Simple, Fast, and Practical Non-Blocking and Blocking Concurrent Queue Algorithms. In *Proceedings of the 15th ACM Symposium on Principles of Distributed Computing (PODC '96)*, pp. 267–275.
- Adve, S. V., & Gharachorloo, K. (1996). Shared Memory Consistency Models: A Tutorial. *IEEE Computer*, 29(12), 66–76.

## Licencia

MIT — ver [LICENSE](./LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com/)
