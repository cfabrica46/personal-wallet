# Personal Wallet

Registro y planificación financiera personal. Las cuentas físicas indican dónde está el dinero; las virtuales, a qué se destina. La aplicación distingue saldos ejecutados, planes y capacidad de gasto por moneda. No ejecuta pagos ni conecta bancos.

**Solo evaluación con datos sintéticos:** todavía no hay exportación y restauración verificadas.

## Estructura

- [server/](server/README.md): monolito modular Go, API REST y persistencia SQLite.
- [web/](web/README.md): cliente React/TypeScript, compilado estático o Vite con proxy local.
- [docs/](docs/): contexto, dominio, alcance, contratos y decisiones.
- [AGENTS.md](AGENTS.md): instrucciones y límites de autorización; skills locales en `.agents/skills/`.

## Arranque local

Requisitos verificados: Go 1.26.8, Node 22.15.1 y npm 11.6.4. SQLite es pure Go;
no se requiere Docker, servicio remoto ni SQLite CLI.

Desde la raíz, construir la UI:

```sh
cd web
npm ci
npm run build
```

Después, en otra terminal desde la raíz:

```sh
cd server
go run ./cmd/wallet -db synthetic.db
```

Abrir **http://127.0.0.1:8787** o **http://localhost:8787**. El backend sirve `../web/dist` por defecto.
`Ctrl+C` detiene el proceso; repetir el comando reutiliza la misma base. La base
y sus archivos WAL/SHM están excluidos de Git. No usar rutas de datos reales.

Desarrollo con hot reload, dos terminales:

```sh
# Terminal 1, desde server/
go run ./cmd/wallet -db synthetic.db -dev
# Terminal 2, desde web/
npm run dev
```

Abrir **http://127.0.0.1:5173** o **http://localhost:5173** (Vite proxy).
**El backend debe arrancarse con `-dev` si se usa Vite**: sin ese flag los GET
proxied pueden funcionar pero los POST/PUT se rechazan por origen, intencionalmente.
Reiniciar procesos tras cambiar configuración; no borrar bases ni storage para
resolver un 403.

Bind loopback y allowlist de aliases/puertos exactos, sin CORS wildcard. `-addr`
y `-static` cambian puerto local/directorio. Para otro puerto de Vite se requiere
`-dev -dev-port PUERTO` coincidente; nunca se habilitan todos los puertos locales.
`WALLET_API_TARGET` en el entorno de Vite permite apuntar al backend local de prueba
cuando no usa 8787 (default `http://127.0.0.1:8787`); no reescribe el Origin del navegador.
No exponer en LAN/Internet. Otros procesos locales siguen siendo parte del entorno
de confianza; esto no es protección frente a malware local.

## Desarrollo y verificación

Para trabajar en el [backend](server/README.md) o en el [frontend](web/README.md), consultar los comandos y puntos de entrada del componente afectado.
Los [recorridos pendientes de aceptación](docs/STATUS.md) enlazan a casos reproducibles con resultados esperados.

## Qué leer según la tarea

| Pregunta | Fuente |
|---|---|
| ¿Qué problema se quiere resolver? | [Contexto de producto](docs/PRODUCT_CONTEXT.md) |
| ¿Qué reglas comparten las operaciones? | [Dominio e invariantes](docs/DOMAIN.md) |
| ¿Qué incluye cada entrega y de qué depende? | [Hoja de ruta](docs/ROADMAP.md) y [specs por capacidad](docs/specs/) |
| ¿Qué funciona, qué falta validar y quién debe decidir? | [Estado actual](docs/STATUS.md) |
| ¿Por qué este stack y estos dos libros? | [Decisiones de arquitectura](docs/adr/) |
