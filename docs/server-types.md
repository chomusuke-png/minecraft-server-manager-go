# Tipos de servidor

| Tipo | Plugins | Mods |
|---|---|---|
| Paper | Sí | No |
| Fabric | No | Sí |
| Quilt | No | Sí, también los de Fabric |
| Forge | No | Sí |
| NeoForge | No | Sí |
| Arclight | Sí | Sí |
| Vanilla | No | No |

Se elige al crear la instancia. Para cambiarlo después, está en los Ajustes del servidor, en **Versión del servidor**, o con `U` en el menú de consola.

## Versión de Minecraft

Se consulta cuáles soporta el tipo de servidor que elegiste. Vacío toma la más reciente, o escribes la que quieras, incluidas las `-rc`, `-pre` o snapshots que ese loader publique. Si no la soporta, te sugiere las más cercanas: para `1.20.3` en Arclight, por ejemplo, `1.20.4, 1.20.2, 1.20.1`.

Se aceptan la numeración clásica (`1.X`) y la numeración por año que Minecraft usa desde la `26.1`. Si la API del loader no responde, se escribe a mano sin validar.

## Versión del loader

Puedes elegir la más reciente, la estable o escribir una. Si el loader no publicó ninguna estable para esa versión, esa opción no aparece.

| Tipo | Qué es la versión | Qué cuenta como estable |
|---|---|---|
| Paper | Número de build | Canal `default` |
| Fabric | Versión del loader (el instalador siempre es el estable) | La que Fabric marca como estable |
| Quilt | Versión del loader compatible con ese Minecraft | Sin `-beta` ni `-pre` |
| Forge | Lo que publica como `latest` | Lo que publica como `recommended` |
| NeoForge | La última del maven | Sin `-beta` ni `-alpha` |
| Arclight | La build más reciente, que suele ser una snapshot | La última del canal estable |
| Vanilla | No tiene versión propia | |

## Arclight

Corre sobre Forge, NeoForge o Fabric según la versión de Minecraft. Si hay más de una base, primero se elige cuál, y la versión se guarda con la base adelante (`neoforge-1.0.1-8ec9529`).

El primer arranque tarda más porque descarga las librerías del loader. No corre en Java más nuevos que 22: si el tuyo lo es, el programa te ofrece conseguir uno compatible.

## Java

Qué Java pide cada versión se le pregunta a Mojang al instalar y se guarda en `instance.json` como `java_major`. Sin conexión se usa una tabla interna. La descarga automática funciona en Windows y Linux, amd64 y arm64.
