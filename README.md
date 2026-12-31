# Damas SSH

Juego clásico de **Damas 8×8** (*Checkers / Damas Españolas e Inglesas*) en terminal para **2 jugadores por SSH** o **1 jugador contra la CPU**.

Una sola persona levanta el servidor en su red local (o en un VPS) y el segundo jugador se conecta desde cualquier terminal (Linux, macOS o Windows) usando `ssh`, **sin instalar nada**. También puedes jugar offline directo en tu terminal con `--solo`.

## Características

- **Cero instalación para el rival:** se conecta con un solo comando `ssh`.
- **Modo 1 jugador contra la CPU (Minimax + poda Alfa-Beta):** 3 niveles de dificultad (`Fácil`, `Medio` y `Difícil`), disponible tanto en el menú SSH como offline directo con `--solo`.
- **Tablero ajedrezado 8×8 en TrueColor:** perspectiva propia rotada 180° para cada jugador (ambos ven sus fichas abajo avanzando hacia arriba).
- **Dos variantes de reglas:** **Damas Españolas** (*dama voladora*) y **Damas Inglesas** (*dama corta*).
- **Regla tradicional de "soplar" (*huffing*):** sin pistas ni bloqueos de captura obligatoria — si tu rival olvida comer, puedes soplarle la ficha antes de mover.
- **Visibilidad clara de jugadas:** ruta completa del último turno (`○` origen, `◌` paradas intermedias, `✕` ficha comida/soplada), parpadeo dorado breve al recibir la jugada rival y panel lateral de **Últimas jugadas** (se adapta automáticamente a terminales `80×24`).
- **Salas privadas y Partida rápida:** juega con código de 4 letras o emparejamiento automático, con opción de **Revancha** cambiando colores.

---

## Guía rápida de instalación e inicio

### Requisitos (solo en la máquina anfitriona)
- **Go 1.23+** (con `GOTOOLCHAIN=auto` descarga automáticamente la versión del módulo) o **Go 1.25+**.
- El segundo jugador **no necesita Go ni instalar nada**, solo un cliente `ssh` (incluido en Linux, macOS y Windows 10/11).

### Instalación

```bash
# Opción 1: Clonar el repositorio
git clone https://github.com/dufferx/damas-ssh.git
cd damas-ssh
go build -o damas-ssh .

# Opción 2: Instalar directo con Go
go install github.com/dufferx/damas-ssh@latest
```

### Inicio rápido (red local / LAN)

1. **Levanta el servidor en tu máquina:**
   ```bash
   ./damas-ssh
   # o sin compilar:
   go run .
   ```
   Por defecto escucha en `0.0.0.0:23235`. Puedes personalizarlo con variables de entorno:
   ```bash
   HOST=0.0.0.0 PORT=23235 HOST_KEY_PATH=.ssh/host_key ./damas-ssh
   ```

2. **Conéctate tú desde otra terminal:**
   ```bash
   ssh localhost -p 23235 -l tu_nombre
   ```

3. **Tu amigo se conecta desde su PC usando tu IP local:**
   ```bash
   ssh <tu-ip-local> -p 23235 -l nombre_amigo
   ```
   *(Si tienes un firewall activo como `ufw`, permite el puerto con `sudo ufw allow 23235/tcp`.)*

4. **Inicien la partida:**
   - **Con código:** Jugador 1 elige **Crear partida** y comparte el código de 4 caracteres; Jugador 2 elige **Unirse con código**.
   - **Partida rápida:** ambos eligen **Partida rápida** y el servidor los empareja automáticamente al instante.
   - **Contra la CPU:** elige **Dificultad CPU** (`Fácil` / `Medio` / `Difícil`) y luego **Jugar contra CPU**.

### Modo 1 jugador offline (sin SSH)

Puedes jugar directamente contra la CPU en tu terminal sin levantar ningún servidor:

```bash
./damas-ssh --solo
# o eligiendo dificultad y reglas iniciales:
./damas-ssh --solo --dificultad dificil --reglas espanolas
```

*(Valores de `--dificultad`: `facil`, `medio`, `dificil`. Valores de `--reglas`: `espanolas`, `inglesas`.)*

---

## Controles

| Tecla | Acción |
| :--- | :--- |
| `↑ ↓ ← →` / `WASD` / `hjkl` | Mover el cursor |
| `Tab` | Saltar entre tus fichas jugables (o entre los destinos válidos al tener una ficha seleccionada) |
| `Enter` / `Espacio` | Seleccionar ficha / confirmar movimiento (`◎` paso, `◆` captura) |
| `f` | **Soplar** la ficha rival bajo el cursor (si omitió una captura en su turno anterior) |
| `x` / `Esc` | Cancelar selección, terminar un salto múltiple antes de tiempo o volver al menú |
| `q` / `Ctrl+C` | Salir |

En el menú principal usa `←` / `→` sobre **Reglas** para alternar entre **Damas Españolas** y **Damas Inglesas**.

---

## Reglas del juego

### Tablero y objetivo
- Se juega en un tablero de **8×8** (`A–H`, `1–8`) usando las **32 casillas oscuras**.
- Cada jugador comienza con **12 peones (`●`)** en las 3 filas más cercanas: **Rojas** empieza primero y **Blancas** juega segundo.
- **Victoria:** ganas si capturas todas las fichas rivales o si dejas a tu oponente sin ningún movimiento legal en su turno.
- **Empate (Tablas):** se declara empate automáticamente tras **40 jugadas consecutivas** sin capturas ni avance de peones.

### Movimientos y coronación
- **Peón (`●`):** avanza **1 casilla en diagonal hacia adelante** a una casilla vacía, y captura saltando **1 ficha rival hacia adelante** a la casilla vacía inmediata detrás.
- **Saltos múltiples:** si tras capturar una ficha puedes volver a capturar con la misma pieza, puedes encadenar todos los saltos disponibles en el mismo turno (o presionar `x`/`Esc` para detenerte antes, quedando expuesto a que te soplen).
- **Coronación a Dama (`♛`):** al llegar a la última fila del tablero rival, el peón se corona en **Dama** y termina el turno.

### Variantes disponibles
- **Damas Españolas *(por defecto)*:** la **Dama es voladora** — puede deslizarse cualquier número de casillas libres en las 4 diagonales y capturar fichas rivales a distancia aterrizando en cualquier casilla vacía detrás de ellas en esa misma diagonal.
- **Damas Inglesas:** la **Dama es corta** — se mueve y captura **1 casilla** a la vez en cualquiera de las 4 diagonales.

### Regla tradicional de "Soplar" (*Huffing*)
- El juego **no bloquea movimientos ni muestra avisos** cuando hay una captura disponible: cada jugador debe estar atento por sí mismo.
- Si un jugador omite una captura (mueve otra ficha, hace un movimiento simple con la ficha que podía comer, o detiene un salto múltiple antes de tiempo), el rival puede **soplar esa ficha** en su turno **antes de hacer su propia jugada**:
  1. Coloca el cursor sobre la ficha rival infractora y presiona **`f`**.
  2. La ficha es eliminada del tablero inmediatamente y el jugador **conserva su turno normal** para mover.
  3. Solo se permite **un soplo** por turno omitido.
  4. Si el rival tampoco se da cuenta y realiza su jugada sin soplar, la oportunidad de soplar expira y el juego continúa normalmente.

---

## Desarrollo y pruebas

```bash
go test -race ./...
go build -o damas-ssh .
```

## Licencia

Este proyecto está bajo la licencia [MIT](LICENSE).
