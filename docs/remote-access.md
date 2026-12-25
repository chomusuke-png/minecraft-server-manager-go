# Acceso remoto al panel

Por defecto el panel solo escucha en la misma máquina (`127.0.0.1:8080`). Para usarlo desde el celular u otro PC, **hazlo con cifrado**: sin él, la contraseña y la sesión viajan legibles para cualquiera en la misma red. Si lo abres sin HTTPS, la consola te lo advierte al arrancar.

De la forma más simple a la más manual:

- **[Tailscale](https://tailscale.com)**: instálalo en la máquina del servidor y en tus dispositivos, arranca el panel con `--addr 0.0.0.0:8080` y entra con la IP de Tailscale. Por esa IP el tráfico va cifrado y solo entran tus dispositivos. El panel también queda visible en tu red local, así que entra siempre por la IP de Tailscale.
- **Un túnel con HTTPS**, como [Cloudflare Tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/): deja el panel en `127.0.0.1:8080` y el túnel lo publica en un dominio tuyo.
- **Un proxy inverso** (Caddy, nginx) con certificado, delante del panel en `127.0.0.1:8080`.
- **HTTPS directo**, si ya tienes un certificado:

  ```bash
  msm serve --addr 0.0.0.0:8443 --tls-cert cert.pem --tls-key key.pem
  ```

## Opciones de `msm serve`

| Opción | Qué hace |
|---|---|
| `--addr` | Dirección y puerto donde escucha. Por defecto `127.0.0.1:8080`; `0.0.0.0:8080` lo abre a la red. |
| `--tls-cert`, `--tls-key` | Certificado y clave para servir HTTPS. Van juntos. |
| `--trusted-proxy` | IP o red del proxy o túnel que está delante del panel, separadas por comas. Ver [abajo](#detrás-de-un-proxy-o-un-túnel). |

## Detrás de un proxy o un túnel

El panel ve a todos los visitantes con la IP del proxy, y cinco contraseñas malas de un desconocido bloquearían la entrada a todos. Para que los distinga, dile desde dónde le habla. Si corre en la misma máquina:

```bash
msm serve --trusted-proxy 127.0.0.1
```

El proxy tiene que agregar la IP del visitante en `X-Forwarded-For`. Cloudflare Tunnel y Caddy lo hacen solos; en nginx hay que ponerlo:

```nginx
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
```

Sin eso, un visitante podría inventar su IP y saltarse el límite de intentos. No uses la opción si nada hace de proxy.

## Protecciones

- Las contraseñas se guardan cifradas con bcrypt.
- Cada cuenta puede activar la [verificación en dos pasos](web-panel.md#verificación-en-dos-pasos). No reemplaza al cifrado: sin HTTPS, quien esté en la misma red puede copiar la sesión ya abierta.
- Después de 5 contraseñas o códigos incorrectos desde la misma IP, el login queda bloqueado 15 minutos para ella.
- Las sesiones duran 12 horas, o 30 días con "mantener la sesión", aunque reinicies el panel.
- Cambiar una contraseña cierra las demás sesiones de esa cuenta. También se pueden [cerrar a mano](web-panel.md#sesiones-abiertas).
