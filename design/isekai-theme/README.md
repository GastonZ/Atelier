# Tema isekai + dragón: propuesta (T3 / S3)

Estado: **PROPUESTA pendiente de aprobación del usuario**. No incluye cambios en Go. La implementación queda para T4 (copy) y T5 (arte + animación).

Contenido:
- `copy-glossary.md`: strings actuales (path:line) → redacción isekai, con prioridad P1/P2, tests afectados y decisiones abiertas D1-D3.
- `direction-a.txt`, `direction-b.txt`, `direction-c.txt`: arte ASCII de 7 bits (sin backticks ni tabs, ancho uniforme). Cada archivo trae un encabezado de 3 líneas, el bloque de arte entre `# --- ART BEGIN ---` / `# --- ART END ---`, el storyboard de 6 cuadros y el mapa de colores (dragonRed / dragonEmber / Lavender).

## Las tres direcciones

**A: "El Portal del Dragón"** (29 filas x 92 columnas)
Vista frontal y simétrica: portal circular doble con banda de runas, y el dragón cruzándolo hacia el espectador.
Las alas pasan por delante del marco y la cabeza y las garras salen del vórtice. Es la imagen más icónica y legible.
Animación: el portal se traza en arco → se encienden las runas → aparecen los ojos → la silueta se revela del centro hacia afuera.

**B: "Círculo de Invocación"** (30 filas x 90 columnas)
Un círculo mágico en perspectiva sobre el suelo, con columnas de luz, y el dragón sentado de perfil en el centro con el ala alzada.
Tiene más tono de ritual ("me invocaron a otro mundo"), pero el perfil se lee peor que el frontal y el círculo achatado hace mucho ruido visual.
Animación: se dibuja el círculo → suben las columnas de luz → el dragón se materializa como brasa (Ember) y se asienta en rojo.

**C: "El Cruce entre Mundos"** (26 filas x 98 columnas)
Es la metáfora isekai literal: a la izquierda, una terminal `> _` (este mundo); al centro, una grieta; a la derecha, un dragón serpentino que sale de la grieta hacia la luna y las montañas.
Cuenta la historia de la app ("abrir un mundo"), pero ocupa casi todo el ancho y la cabeza del dragón queda chica.
Animación: parpadea el cursor → los pasos avanzan y la grieta se abre → aparece el otro mundo → el cuerpo sale columna por columna → llega la cabeza.

## Recomendación: **Dirección A**

- Es la silueta más fuerte y es simétrica. Encaja con el layout actual (`lipgloss.Place(..., Center, Center)`) sin tocar layout.go. Además el rincón superior izquierdo queda libre para la tarjeta de now-playing, que solo se dibuja sobre filas en blanco.
- Mantiene la identidad que ya existe (el dragón en dragonRed, la marca en Lavender) y le suma el portal como elemento isekai.
- La animación es la más barata de implementar: máscaras angulares y radiales sobre un único arte estático. El último cuadro es el arte final, así que la degradación es trivial.
- Si el usuario quiere más narrativa, C sirve para un segundo plano (por ejemplo la pantalla de "Hasta el próximo cruce" al salir), no como bienvenida.

## Notas para T5 (no son decisiones de esta tarea)

- **Entra en más terminales.** Hoy la pantalla completa exige `Width >= DragonCols` y `Height >= DragonRows+6`. El arte actual (42x100) necesita 48 filas, así que una terminal común de 120x40 cae al fallback. Con A (29x92) alcanza con unas 36-38 filas: el bloque completo es arte + 7 líneas, o + 9 con el llamado a setup. Con B harían falta unas 37-39 y con C unas 33-35. `TestDragonArtDimensions` (20-50 filas, 60-100 columnas, ancho uniforme) acepta las tres direcciones. Los casos de view_test.go (50x20 → fallback, 120x50 → completo) siguen valiendo.
- **Degradación.** Sin animación (último cuadro directo) cuando: la terminal es más chica que el arte (fallback actual), `NO_COLOR` está definido, la salida no es TTY o el usuario presiona cualquier tecla (que saltea la animación y además se procesa normalmente). La animación corre una sola vez, al arrancar, con `tea.Tick` de 80-120 ms. No debe frenar el input.
- **Colores.** Los colores salen de styles.go (`DragonRedStyle`, `DragonEmberStyle`, `TaglineStyle`/Lavender). El render por color requiere una máscara por carácter, o sea un segundo arte paralelo o reglas por conjunto de caracteres. Conviene definirlo en el diseño de T5.

## Verificación de los archivos de arte

Script de verificación (Python, solo lectura) sobre el bloque entre los marcadores:

| Archivo | Filas | Columnas (uniforme) | 7 bits | Tabs | Backticks | CR | Encabezado | Cuadros |
|---|---|---|---|---|---|---|---|---|
| direction-a.txt | 29 | 92 | sí | 0 | 0 | 0 | 3 líneas | 6 |
| direction-b.txt | 30 | 90 | sí | 0 | 0 | 0 | 3 líneas | 6 |
| direction-c.txt | 26 | 98 | sí | 0 | 0 | 0 | 3 líneas | 6 |
