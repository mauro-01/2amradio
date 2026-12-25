// Translations for 2amradio. No build step and no network: the whole table
// ships inside this module, so the site stays self-hostable.
//
// MESSAGES is deliberately written as strict JSON (quoted keys, no trailing
// commas, no comments) because internal/site/site_test.go parses it and
// requires every language to define exactly the same keys as "en". A value is
// either a string or an object of plural forms keyed by the Intl.PluralRules
// categories ("one", "few", "many", "other"); "{name}" style placeholders are
// filled in by t().

export const LANGUAGES = [
  { code: 'en', name: 'English' },
  { code: 'es', name: 'Español' },
  { code: 'pt', name: 'Português' },
  { code: 'fr', name: 'Français' },
  { code: 'de', name: 'Deutsch' },
  { code: 'it', name: 'Italiano' },
  { code: 'ko', name: '한국어' },
  { code: 'ja', name: '日本語' },
  { code: 'ru', name: 'Русский' }
];

export const MESSAGES = {
  "en": {
    "meta_description": "Live radio from places where the local time is about 2:00 AM.",
    "tagline": "Radio from places where the local time is between 2:00 and 3:00 AM.",
    "language_label": "Language",
    "autoplay": "Autoplay",
    "autoplay_hint": "Play a random station when you arrive, and again when the list updates.",
    "autoplay_blocked": "Your browser blocked the sound — press start to listen.",
    "autoplay_start": "Start listening",
    "on_air_now": "On air now",
    "another_station": "Another station",
    "empty_list": "It is not between 2:00 and 3:00 AM anywhere in the catalog right now. Try again in a little while.",
    "credit": "Streams come from the {site} community. Nothing is recorded here; the audio plays straight from each station.",
    "storage_summary": "Where is my data stored?",
    "storage_body": "Favorites (★), hidden stations, “Failing” marks, your language and the autoplay setting are kept only in this browser — never on a server. Clearing your browsing data, using another browser or device, a different address (localhost or 127.0.0.1), or a private window means they start empty. The Clear button removes all of it.",
    "clear_saved": "Clear saved data",
    "status_connecting": "Connecting…",
    "status_on_air": "On air.",
    "status_buffering": "Buffering…",
    "status_stalled": "The stream stalled — try another station.",
    "status_error": "That stream could not be played. Try another station.",
    "show_hidden": "Show {n} hidden",
    "hide_hidden": "Hide {n} hidden",
    "favorites_only": "★ only ({n})",
    "show_all": "Show all",
    "empty_favorites": "Your favorites are not in the catalog right now.",
    "empty_hidden": "Every station in this hour is hidden — use the button above to show them.",
    "updates_now": "updating now",
    "updates_in": "updates in {n} min",
    "notify_updating_now": "Radio list is updating now…",
    "notify_updating_in": {
      "one": "Radio list is updating in {n} minute",
      "other": "Radio list is updating in {n} minutes"
    },
    "rollover_notice": "{name}: it is 3:00 AM there — starting a fresh list.",
    "failing_you_marked": "Failing — you marked this {age}.",
    "failing_aged": "Failed {age} — you can retry when you like.",
    "age_just_now": "just now",
    "age_minutes": "{n} min ago",
    "age_hours": "{n} h ago",
    "age_days": {
      "one": "{n} day ago",
      "other": "{n} days ago"
    },
    "catalog_meta": "{n} stations in the catalog",
    "catalog_meta_skipped": " ({n} without a usable timezone)",
    "catalog_meta_built": ", built {date}.",
    "catalog_error": "Could not load the catalog ({error}). Retrying shortly…",
    "stored_counts": "Stored in this browser: {favorites} · {failing} · {hidden}.",
    "count_favorites": {
      "one": "{n} favorite",
      "other": "{n} favorites"
    },
    "count_failing": "{n} failing",
    "count_hidden": "{n} hidden",
    "title_fav_save": "Save as a favorite (kept in this browser only)",
    "title_fav_saved": "Saved as a favorite — click to remove",
    "title_fav_remove": "Remove from favorites",
    "title_star_saved": "Saved as a favorite",
    "title_failing_mark": "Mark this station as failing (kept in this browser only)",
    "title_failing_retry": "Try this station again — a successful start clears the mark",
    "title_dismiss": "Remove this mark",
    "title_hide": "Hide in this browser only",
    "btn_play": "Play",
    "btn_playing": "Playing",
    "btn_retry": "Retry",
    "btn_failing": "Failing",
    "btn_hide": "Hide",
    "btn_unhide": "Unhide",
    "btn_dismiss": "Dismiss",
    "confirm_clear": "Clear everything this page saved in this browser: favorites, failing marks, hidden stations, language and autoplay? This cannot be undone.",
    "radios_found": "{n} radios found",
    "page_prev": "Previous",
    "page_next": "Next",
    "page_of": "Page {page} of {pages}",
    "pager_label": "List pages",
    "live_in": "Next 2 AM there in {time}",
    "duration_h": "{h} h",
    "duration_hm": "{h} h {m} min",
    "duration_m": "{m} min",
    "footer_repo": "Source code on GitHub"
  },
  "es": {
    "meta_description": "Radio en directo desde lugares donde la hora local ronda las 2:00 de la madrugada.",
    "tagline": "Radio desde lugares donde la hora local está entre las 2:00 y las 3:00 de la madrugada.",
    "language_label": "Idioma",
    "autoplay": "Reproducción automática",
    "autoplay_hint": "Reproduce una emisora al azar al entrar y de nuevo cuando se actualiza la lista.",
    "autoplay_blocked": "El navegador bloqueó el sonido: pulsa iniciar para escuchar.",
    "autoplay_start": "Empezar a escuchar",
    "on_air_now": "Ahora en el aire",
    "another_station": "Otra emisora",
    "empty_list": "Ahora mismo no son las 2:00 de la madrugada en ningún lugar del catálogo. Vuelve a intentarlo en un rato.",
    "credit": "Las emisiones vienen de la comunidad {site}. Aquí no se graba nada; el audio se reproduce directamente desde cada emisora.",
    "storage_summary": "¿Dónde se guardan mis datos?",
    "storage_body": "Los favoritos (★), las emisoras ocultas, las marcas de «Fallo», el idioma y la opción de reproducción automática se guardan solo en este navegador, nunca en un servidor. Si borras los datos de navegación, usas otro navegador o dispositivo, entras desde otra dirección (localhost o 127.0.0.1) o abres una ventana privada, todo empieza vacío. El botón Borrar lo elimina todo.",
    "clear_saved": "Borrar datos guardados",
    "status_connecting": "Conectando…",
    "status_on_air": "En el aire.",
    "status_buffering": "Cargando…",
    "status_stalled": "La emisión se ha detenido: prueba otra emisora.",
    "status_error": "No se ha podido reproducir esa emisión. Prueba otra emisora.",
    "show_hidden": "Mostrar {n} ocultas",
    "hide_hidden": "Ocultar {n} ocultas",
    "favorites_only": "Solo ★ ({n})",
    "show_all": "Ver todas",
    "empty_favorites": "Tus favoritas no están en el catálogo ahora mismo.",
    "empty_hidden": "Todas las emisoras de esta hora están ocultas: usa el botón de arriba para mostrarlas.",
    "updates_now": "actualizando ahora",
    "updates_in": "se actualiza en {n} min",
    "notify_updating_now": "La lista de radios se está actualizando…",
    "notify_updating_in": {
      "one": "La lista de radios se actualiza en {n} minuto",
      "other": "La lista de radios se actualiza en {n} minutos"
    },
    "rollover_notice": "{name}: allí son las 3:00 de la madrugada — empezamos una lista nueva.",
    "failing_you_marked": "Fallo — la marcaste {age}.",
    "failing_aged": "Falló {age} — puedes volver a intentarlo cuando quieras.",
    "age_just_now": "ahora mismo",
    "age_minutes": "hace {n} min",
    "age_hours": "hace {n} h",
    "age_days": {
      "one": "hace {n} día",
      "other": "hace {n} días"
    },
    "catalog_meta": "{n} emisoras en el catálogo",
    "catalog_meta_skipped": " ({n} sin zona horaria utilizable)",
    "catalog_meta_built": ", generado {date}.",
    "catalog_error": "No se ha podido cargar el catálogo ({error}). Reintentando en breve…",
    "stored_counts": "Guardado en este navegador: {favorites} · {failing} · {hidden}.",
    "count_favorites": {
      "one": "{n} favorita",
      "other": "{n} favoritas"
    },
    "count_failing": "{n} con fallo",
    "count_hidden": "{n} ocultas",
    "title_fav_save": "Guardar como favorita (solo en este navegador)",
    "title_fav_saved": "Guardada como favorita: pulsa para quitarla",
    "title_fav_remove": "Quitar de favoritas",
    "title_star_saved": "Guardada como favorita",
    "title_failing_mark": "Marcar esta emisora como fallida (solo en este navegador)",
    "title_failing_retry": "Probar esta emisora otra vez: si suena, se quita la marca",
    "title_dismiss": "Quitar esta marca",
    "title_hide": "Ocultar solo en este navegador",
    "btn_play": "Reproducir",
    "btn_playing": "Sonando",
    "btn_retry": "Reintentar",
    "btn_failing": "Fallo",
    "btn_hide": "Ocultar",
    "btn_unhide": "Mostrar",
    "btn_dismiss": "Descartar",
    "confirm_clear": "¿Borrar todo lo que esta página guardó en este navegador: favoritas, marcas de fallo, emisoras ocultas, idioma y reproducción automática? No se puede deshacer.",
    "radios_found": "{n} emisoras encontradas",
    "page_prev": "Anterior",
    "page_next": "Siguiente",
    "page_of": "Página {page} de {pages}",
    "pager_label": "Páginas de la lista",
    "live_in": "Vuelve a las 2:00 dentro de {time}",
    "duration_h": "{h} h",
    "duration_hm": "{h} h {m} min",
    "duration_m": "{m} min",
    "footer_repo": "Código fuente en GitHub"
  },
  "pt": {
    "meta_description": "Rádio ao vivo de lugares onde o horário local é por volta das 2:00 da manhã.",
    "tagline": "Rádio de lugares onde o horário local está entre 2:00 e 3:00 da manhã.",
    "language_label": "Idioma",
    "autoplay": "Reprodução automática",
    "autoplay_hint": "Toca uma rádio aleatória ao entrar e de novo quando a lista é atualizada.",
    "autoplay_blocked": "O navegador bloqueou o som — toque em iniciar para ouvir.",
    "autoplay_start": "Começar a ouvir",
    "on_air_now": "No ar agora",
    "another_station": "Outra rádio",
    "empty_list": "Agora não são 2:00 da manhã em nenhum lugar do catálogo. Tente de novo em alguns minutos.",
    "credit": "As transmissões vêm da comunidade {site}. Nada é gravado aqui; o áudio toca direto de cada rádio.",
    "storage_summary": "Onde ficam meus dados?",
    "storage_body": "Favoritas (★), rádios ocultas, marcas de “Falha”, o idioma e a opção de reprodução automática ficam só neste navegador — nunca em um servidor. Limpar os dados de navegação, usar outro navegador ou aparelho, acessar por outro endereço (localhost ou 127.0.0.1) ou abrir uma janela anônima faz tudo começar vazio. O botão Apagar remove tudo isso.",
    "clear_saved": "Apagar dados salvos",
    "status_connecting": "Conectando…",
    "status_on_air": "No ar.",
    "status_buffering": "Carregando…",
    "status_stalled": "A transmissão travou — tente outra rádio.",
    "status_error": "Não foi possível tocar essa transmissão. Tente outra rádio.",
    "show_hidden": "Mostrar {n} ocultas",
    "hide_hidden": "Ocultar {n} ocultas",
    "favorites_only": "Só ★ ({n})",
    "show_all": "Mostrar todas",
    "empty_favorites": "Suas favoritas não estão no catálogo agora.",
    "empty_hidden": "Todas as rádios desta hora estão ocultas — use o botão acima para mostrá-las.",
    "updates_now": "atualizando agora",
    "updates_in": "atualiza em {n} min",
    "notify_updating_now": "A lista de rádios está sendo atualizada…",
    "notify_updating_in": {
      "one": "A lista de rádios atualiza em {n} minuto",
      "other": "A lista de rádios atualiza em {n} minutos"
    },
    "rollover_notice": "{name}: lá são 3:00 da manhã — começando uma lista nova.",
    "failing_you_marked": "Falha — você marcou {age}.",
    "failing_aged": "Falhou {age} — você pode tentar de novo quando quiser.",
    "age_just_now": "agora mesmo",
    "age_minutes": "há {n} min",
    "age_hours": "há {n} h",
    "age_days": {
      "one": "há {n} dia",
      "other": "há {n} dias"
    },
    "catalog_meta": "{n} rádios no catálogo",
    "catalog_meta_skipped": " ({n} sem fuso horário utilizável)",
    "catalog_meta_built": ", gerado {date}.",
    "catalog_error": "Não foi possível carregar o catálogo ({error}). Tentando de novo em instantes…",
    "stored_counts": "Salvo neste navegador: {favorites} · {failing} · {hidden}.",
    "count_favorites": {
      "one": "{n} favorita",
      "other": "{n} favoritas"
    },
    "count_failing": "{n} com falha",
    "count_hidden": "{n} ocultas",
    "title_fav_save": "Salvar como favorita (só neste navegador)",
    "title_fav_saved": "Salva como favorita — toque para remover",
    "title_fav_remove": "Remover das favoritas",
    "title_star_saved": "Salva como favorita",
    "title_failing_mark": "Marcar esta rádio como falhando (só neste navegador)",
    "title_failing_retry": "Tentar esta rádio de novo — se tocar, a marca sai",
    "title_dismiss": "Remover esta marca",
    "title_hide": "Ocultar só neste navegador",
    "btn_play": "Tocar",
    "btn_playing": "Tocando",
    "btn_retry": "Tentar de novo",
    "btn_failing": "Falha",
    "btn_hide": "Ocultar",
    "btn_unhide": "Mostrar",
    "btn_dismiss": "Dispensar",
    "confirm_clear": "Apagar tudo o que esta página salvou neste navegador: favoritas, marcas de falha, rádios ocultas, idioma e reprodução automática? Não dá para desfazer.",
    "radios_found": "{n} rádios encontradas",
    "page_prev": "Anterior",
    "page_next": "Próxima",
    "page_of": "Página {page} de {pages}",
    "pager_label": "Páginas da lista",
    "live_in": "Volta às 2:00 em {time}",
    "duration_h": "{h} h",
    "duration_hm": "{h} h {m} min",
    "duration_m": "{m} min",
    "footer_repo": "Código-fonte no GitHub"
  },
  "fr": {
    "meta_description": "Radio en direct depuis des lieux où il est environ 2 h du matin.",
    "tagline": "Radio de lieux où il est entre 2 h et 3 h du matin.",
    "language_label": "Langue",
    "autoplay": "Lecture automatique",
    "autoplay_hint": "Joue une radio au hasard à l'arrivée, et de nouveau quand la liste se met à jour.",
    "autoplay_blocked": "Le navigateur a bloqué le son — appuyez sur démarrer pour écouter.",
    "autoplay_start": "Démarrer l'écoute",
    "on_air_now": "À l'antenne",
    "another_station": "Une autre radio",
    "empty_list": "Il n'est 2 h du matin nulle part dans le catalogue en ce moment. Réessayez dans un instant.",
    "credit": "Les flux viennent de la communauté {site}. Rien n'est enregistré ici ; l'audio est diffusé directement depuis chaque radio.",
    "storage_summary": "Où sont stockées mes données ?",
    "storage_body": "Les favoris (★), les radios masquées, les marques « Échec », la langue et le réglage de lecture automatique restent uniquement dans ce navigateur — jamais sur un serveur. Effacer les données de navigation, utiliser un autre navigateur ou appareil, passer par une autre adresse (localhost ou 127.0.0.1) ou une fenêtre privée repart de zéro. Le bouton Effacer retire tout cela.",
    "clear_saved": "Effacer les données enregistrées",
    "status_connecting": "Connexion…",
    "status_on_air": "À l'antenne.",
    "status_buffering": "Mise en mémoire tampon…",
    "status_stalled": "Le flux s'est interrompu — essayez une autre radio.",
    "status_error": "Ce flux n'a pas pu être lu. Essayez une autre radio.",
    "show_hidden": "Afficher {n} masquées",
    "hide_hidden": "Masquer {n} masquées",
    "favorites_only": "★ seulement ({n})",
    "show_all": "Tout afficher",
    "empty_favorites": "Vos favoris ne sont pas dans le catalogue en ce moment.",
    "empty_hidden": "Toutes les radios de cette heure sont masquées — utilisez le bouton ci-dessus pour les afficher.",
    "updates_now": "mise à jour en cours",
    "updates_in": "mise à jour dans {n} min",
    "notify_updating_now": "La liste des radios se met à jour…",
    "notify_updating_in": {
      "one": "La liste des radios se met à jour dans {n} minute",
      "other": "La liste des radios se met à jour dans {n} minutes"
    },
    "rollover_notice": "{name} : il est 3 h du matin là-bas — nouvelle liste.",
    "failing_you_marked": "Échec — vous l'avez signalée {age}.",
    "failing_aged": "A échoué {age} — vous pouvez réessayer quand vous voulez.",
    "age_just_now": "à l'instant",
    "age_minutes": "il y a {n} min",
    "age_hours": "il y a {n} h",
    "age_days": {
      "one": "il y a {n} jour",
      "other": "il y a {n} jours"
    },
    "catalog_meta": "{n} radios dans le catalogue",
    "catalog_meta_skipped": " ({n} sans fuseau horaire exploitable)",
    "catalog_meta_built": ", généré le {date}.",
    "catalog_error": "Impossible de charger le catalogue ({error}). Nouvelle tentative dans un instant…",
    "stored_counts": "Stocké dans ce navigateur : {favorites} · {failing} · {hidden}.",
    "count_favorites": {
      "one": "{n} favori",
      "other": "{n} favoris"
    },
    "count_failing": "{n} en échec",
    "count_hidden": "{n} masquées",
    "title_fav_save": "Ajouter aux favoris (dans ce navigateur uniquement)",
    "title_fav_saved": "Dans les favoris — cliquez pour retirer",
    "title_fav_remove": "Retirer des favoris",
    "title_star_saved": "Dans les favoris",
    "title_failing_mark": "Signaler cette radio comme en échec (dans ce navigateur uniquement)",
    "title_failing_retry": "Réessayer cette radio — un démarrage réussi efface la marque",
    "title_dismiss": "Retirer cette marque",
    "title_hide": "Masquer dans ce navigateur uniquement",
    "btn_play": "Écouter",
    "btn_playing": "En cours",
    "btn_retry": "Réessayer",
    "btn_failing": "Échec",
    "btn_hide": "Masquer",
    "btn_unhide": "Afficher",
    "btn_dismiss": "Ignorer",
    "confirm_clear": "Effacer tout ce que cette page a enregistré dans ce navigateur : favoris, marques d'échec, radios masquées, langue et lecture automatique ? Action irréversible.",
    "radios_found": "{n} radios trouvées",
    "page_prev": "Précédent",
    "page_next": "Suivant",
    "page_of": "Page {page} sur {pages}",
    "pager_label": "Pages de la liste",
    "live_in": "De retour à 2 h dans {time}",
    "duration_h": "{h} h",
    "duration_hm": "{h} h {m} min",
    "duration_m": "{m} min",
    "footer_repo": "Code source sur GitHub"
  },
  "de": {
    "meta_description": "Live-Radio von Orten, an denen es gerade etwa 2:00 Uhr morgens ist.",
    "tagline": "Radio von Orten, an denen es gerade zwischen 2:00 und 3:00 Uhr morgens ist.",
    "language_label": "Sprache",
    "autoplay": "Automatisch abspielen",
    "autoplay_hint": "Spielt beim Besuch einen zufälligen Sender und erneut, wenn die Liste aktualisiert wird.",
    "autoplay_blocked": "Der Browser hat den Ton blockiert — zum Hören auf Start drücken.",
    "autoplay_start": "Jetzt hören",
    "on_air_now": "Jetzt auf Sendung",
    "another_station": "Anderer Sender",
    "empty_list": "Im Katalog ist es gerade nirgends zwischen 2:00 und 3:00 Uhr morgens. Versuch es gleich noch einmal.",
    "credit": "Die Streams kommen von der {site}-Community. Hier wird nichts aufgezeichnet; das Audio läuft direkt von jedem Sender.",
    "storage_summary": "Wo werden meine Daten gespeichert?",
    "storage_body": "Favoriten (★), ausgeblendete Sender, „Fehler“-Markierungen, die Sprache und die Autoplay-Einstellung bleiben nur in diesem Browser — nie auf einem Server. Wenn du Browserdaten löschst, einen anderen Browser oder ein anderes Gerät nutzt, über eine andere Adresse kommst (localhost oder 127.0.0.1) oder ein privates Fenster öffnest, ist alles leer. Die Schaltfläche Löschen entfernt alles davon.",
    "clear_saved": "Gespeicherte Daten löschen",
    "status_connecting": "Verbinde…",
    "status_on_air": "Auf Sendung.",
    "status_buffering": "Puffere…",
    "status_stalled": "Der Stream stockt — versuch einen anderen Sender.",
    "status_error": "Dieser Stream konnte nicht abgespielt werden. Versuch einen anderen Sender.",
    "show_hidden": "{n} ausgeblendete zeigen",
    "hide_hidden": "{n} ausgeblendete verbergen",
    "favorites_only": "Nur ★ ({n})",
    "show_all": "Alle zeigen",
    "empty_favorites": "Deine Favoriten sind gerade nicht im Katalog.",
    "empty_hidden": "Alle Sender dieser Stunde sind ausgeblendet — mit der Schaltfläche oben kannst du sie zeigen.",
    "updates_now": "wird aktualisiert",
    "updates_in": "Aktualisierung in {n} Min.",
    "notify_updating_now": "Die Senderliste wird gerade aktualisiert…",
    "notify_updating_in": {
      "one": "Die Senderliste wird in {n} Minute aktualisiert",
      "other": "Die Senderliste wird in {n} Minuten aktualisiert"
    },
    "rollover_notice": "{name}: dort ist es jetzt 3:00 Uhr — neue Liste wird geladen.",
    "failing_you_marked": "Fehler — von dir markiert {age}.",
    "failing_aged": "Fehlgeschlagen {age} — du kannst es jederzeit erneut versuchen.",
    "age_just_now": "gerade eben",
    "age_minutes": "vor {n} Min.",
    "age_hours": "vor {n} Std.",
    "age_days": {
      "one": "vor {n} Tag",
      "other": "vor {n} Tagen"
    },
    "catalog_meta": "{n} Sender im Katalog",
    "catalog_meta_skipped": " ({n} ohne nutzbare Zeitzone)",
    "catalog_meta_built": ", erstellt am {date}.",
    "catalog_error": "Der Katalog konnte nicht geladen werden ({error}). Neuer Versuch in Kürze…",
    "stored_counts": "In diesem Browser gespeichert: {favorites} · {failing} · {hidden}.",
    "count_favorites": {
      "one": "{n} Favorit",
      "other": "{n} Favoriten"
    },
    "count_failing": "{n} mit Fehler",
    "count_hidden": "{n} ausgeblendet",
    "title_fav_save": "Als Favorit speichern (nur in diesem Browser)",
    "title_fav_saved": "Als Favorit gespeichert — zum Entfernen klicken",
    "title_fav_remove": "Aus Favoriten entfernen",
    "title_star_saved": "Als Favorit gespeichert",
    "title_failing_mark": "Diesen Sender als fehlerhaft markieren (nur in diesem Browser)",
    "title_failing_retry": "Diesen Sender erneut versuchen — ein erfolgreicher Start löscht die Markierung",
    "title_dismiss": "Diese Markierung entfernen",
    "title_hide": "Nur in diesem Browser ausblenden",
    "btn_play": "Abspielen",
    "btn_playing": "Läuft",
    "btn_retry": "Erneut",
    "btn_failing": "Fehler",
    "btn_hide": "Ausblenden",
    "btn_unhide": "Einblenden",
    "btn_dismiss": "Verwerfen",
    "confirm_clear": "Alles löschen, was diese Seite in diesem Browser gespeichert hat: Favoriten, Fehlermarkierungen, ausgeblendete Sender, Sprache und Autoplay? Das lässt sich nicht rückgängig machen.",
    "radios_found": "{n} Sender gefunden",
    "page_prev": "Zurück",
    "page_next": "Weiter",
    "page_of": "Seite {page} von {pages}",
    "pager_label": "Listenseiten",
    "live_in": "Wieder um 2:00 in {time}",
    "duration_h": "{h} Std.",
    "duration_hm": "{h} Std. {m} Min.",
    "duration_m": "{m} Min.",
    "footer_repo": "Quellcode auf GitHub"
  },
  "it": {
    "meta_description": "Radio in diretta da luoghi dove l'ora locale è circa le 2:00 di notte.",
    "tagline": "Radio da luoghi dove l'ora locale è tra le 2:00 e le 3:00 di notte.",
    "language_label": "Lingua",
    "autoplay": "Riproduzione automatica",
    "autoplay_hint": "Riproduce una radio a caso all'arrivo e di nuovo quando l'elenco si aggiorna.",
    "autoplay_blocked": "Il browser ha bloccato l'audio — premi avvia per ascoltare.",
    "autoplay_start": "Inizia ad ascoltare",
    "on_air_now": "In onda ora",
    "another_station": "Un'altra radio",
    "empty_list": "In questo momento non sono le 2:00 di notte da nessuna parte nel catalogo. Riprova tra poco.",
    "credit": "Gli stream arrivano dalla community {site}. Qui non viene registrato nulla; l'audio parte direttamente da ogni radio.",
    "storage_summary": "Dove vengono salvati i miei dati?",
    "storage_body": "Preferiti (★), radio nascoste, i segni «Guasto», la lingua e l'impostazione di riproduzione automatica restano solo in questo browser — mai su un server. Cancellare i dati di navigazione, usare un altro browser o dispositivo, un indirizzo diverso (localhost o 127.0.0.1) o una finestra privata fa ripartire tutto da zero. Il pulsante Cancella rimuove tutto questo.",
    "clear_saved": "Cancella i dati salvati",
    "status_connecting": "Connessione…",
    "status_on_air": "In onda.",
    "status_buffering": "Caricamento…",
    "status_stalled": "Lo stream si è fermato — prova un'altra radio.",
    "status_error": "Non è stato possibile riprodurre quello stream. Prova un'altra radio.",
    "show_hidden": "Mostra {n} nascoste",
    "hide_hidden": "Nascondi {n} nascoste",
    "favorites_only": "Solo ★ ({n})",
    "show_all": "Mostra tutte",
    "empty_favorites": "I tuoi preferiti non sono nel catalogo in questo momento.",
    "empty_hidden": "Tutte le radio di quest'ora sono nascoste — usa il pulsante qui sopra per mostrarle.",
    "updates_now": "aggiornamento in corso",
    "updates_in": "aggiorna tra {n} min",
    "notify_updating_now": "L'elenco delle radio si sta aggiornando…",
    "notify_updating_in": {
      "one": "L'elenco delle radio si aggiorna tra {n} minuto",
      "other": "L'elenco delle radio si aggiorna tra {n} minuti"
    },
    "rollover_notice": "{name}: lì sono le 3:00 di notte — comincia un nuovo elenco.",
    "failing_you_marked": "Guasto — l'hai segnalata {age}.",
    "failing_aged": "Guasto {age} — puoi riprovare quando vuoi.",
    "age_just_now": "proprio ora",
    "age_minutes": "{n} min fa",
    "age_hours": "{n} h fa",
    "age_days": {
      "one": "{n} giorno fa",
      "other": "{n} giorni fa"
    },
    "catalog_meta": "{n} radio nel catalogo",
    "catalog_meta_skipped": " ({n} senza fuso orario utilizzabile)",
    "catalog_meta_built": ", generato {date}.",
    "catalog_error": "Impossibile caricare il catalogo ({error}). Nuovo tentativo tra poco…",
    "stored_counts": "Salvato in questo browser: {favorites} · {failing} · {hidden}.",
    "count_favorites": {
      "one": "{n} preferito",
      "other": "{n} preferiti"
    },
    "count_failing": "{n} con guasto",
    "count_hidden": "{n} nascoste",
    "title_fav_save": "Salva tra i preferiti (solo in questo browser)",
    "title_fav_saved": "Salvata tra i preferiti — clicca per togliere",
    "title_fav_remove": "Togli dai preferiti",
    "title_star_saved": "Salvata tra i preferiti",
    "title_failing_mark": "Segna questa radio come guasta (solo in questo browser)",
    "title_failing_retry": "Riprova questa radio — se parte, il segno sparisce",
    "title_dismiss": "Rimuovi questo segno",
    "title_hide": "Nascondi solo in questo browser",
    "btn_play": "Ascolta",
    "btn_playing": "In onda",
    "btn_retry": "Riprova",
    "btn_failing": "Guasto",
    "btn_hide": "Nascondi",
    "btn_unhide": "Mostra",
    "btn_dismiss": "Ignora",
    "confirm_clear": "Cancellare tutto quello che questa pagina ha salvato in questo browser: preferiti, segni di guasto, radio nascoste, lingua e riproduzione automatica? Non si può annullare.",
    "radios_found": "{n} radio trovate",
    "page_prev": "Precedente",
    "page_next": "Successiva",
    "page_of": "Pagina {page} di {pages}",
    "pager_label": "Pagine dell'elenco",
    "live_in": "Di nuovo alle 2:00 tra {time}",
    "duration_h": "{h} h",
    "duration_hm": "{h} h {m} min",
    "duration_m": "{m} min",
    "footer_repo": "Codice sorgente su GitHub"
  },
  "ko": {
    "meta_description": "현지 시각이 새벽 2시쯤인 곳에서 나오는 라이브 라디오.",
    "tagline": "현지 시각이 새벽 2시에서 3시 사이인 곳의 라디오.",
    "language_label": "언어",
    "autoplay": "자동 재생",
    "autoplay_hint": "방문하면 무작위 방송을 재생하고, 목록이 갱신되면 다시 재생합니다.",
    "autoplay_blocked": "브라우저가 소리를 차단했습니다 — 시작을 눌러 들으세요.",
    "autoplay_start": "듣기 시작",
    "on_air_now": "지금 방송 중",
    "another_station": "다른 방송",
    "empty_list": "지금은 카탈로그 어디에도 새벽 2시인 곳이 없습니다. 잠시 후 다시 시도해 보세요.",
    "credit": "스트림은 {site} 커뮤니티에서 제공합니다. 여기서는 아무것도 녹음하지 않으며, 소리는 각 방송국에서 바로 재생됩니다.",
    "storage_summary": "내 데이터는 어디에 저장되나요?",
    "storage_body": "즐겨찾기(★), 숨긴 방송, ‘고장’ 표시, 언어와 자동 재생 설정은 이 브라우저에만 저장되며 서버에는 전혀 저장되지 않습니다. 브라우저 데이터를 지우거나 다른 브라우저·기기로 접속하거나 다른 주소(localhost 또는 127.0.0.1)나 시크릿 창을 쓰면 모두 비어 있는 상태로 시작합니다. ‘저장된 데이터 지우기’ 버튼으로 이 모든 것을 지울 수 있습니다.",
    "clear_saved": "저장된 데이터 지우기",
    "status_connecting": "연결 중…",
    "status_on_air": "방송 중.",
    "status_buffering": "버퍼링…",
    "status_stalled": "스트림이 멈췄습니다 — 다른 방송을 시도해 보세요.",
    "status_error": "이 스트림을 재생할 수 없습니다. 다른 방송을 시도해 보세요.",
    "show_hidden": "숨긴 방송 {n}개 보기",
    "hide_hidden": "숨긴 방송 {n}개 감추기",
    "favorites_only": "★만 ({n})",
    "show_all": "전체 보기",
    "empty_favorites": "지금은 즐겨찾기가 카탈로그에 없습니다.",
    "empty_hidden": "이 시간대의 방송이 모두 숨겨져 있습니다 — 위 버튼으로 다시 표시하세요.",
    "updates_now": "지금 갱신 중",
    "updates_in": "{n}분 후 갱신",
    "notify_updating_now": "방송 목록을 갱신하는 중…",
    "notify_updating_in": {
      "one": "방송 목록이 {n}분 후 갱신됩니다",
      "other": "방송 목록이 {n}분 후 갱신됩니다"
    },
    "rollover_notice": "{name}: 그곳이 새벽 3시가 되어 새 목록을 시작합니다.",
    "failing_you_marked": "고장 — {age}에 표시함.",
    "failing_aged": "{age}에 실패함 — 원할 때 다시 시도해 보세요.",
    "age_just_now": "방금",
    "age_minutes": "{n}분 전",
    "age_hours": "{n}시간 전",
    "age_days": {
      "one": "{n}일 전",
      "other": "{n}일 전"
    },
    "catalog_meta": "카탈로그에 방송 {n}개",
    "catalog_meta_skipped": " (시간대를 알 수 없는 {n}개)",
    "catalog_meta_built": ", {date} 생성.",
    "catalog_error": "카탈로그를 불러오지 못했습니다({error}). 곧 다시 시도합니다…",
    "stored_counts": "이 브라우저에 저장됨: {favorites} · {failing} · {hidden}.",
    "count_favorites": {
      "one": "즐겨찾기 {n}개",
      "other": "즐겨찾기 {n}개"
    },
    "count_failing": "고장 {n}개",
    "count_hidden": "숨김 {n}개",
    "title_fav_save": "즐겨찾기에 저장 (이 브라우저에만)",
    "title_fav_saved": "즐겨찾기에 저장됨 — 눌러서 해제",
    "title_fav_remove": "즐겨찾기에서 빼기",
    "title_star_saved": "즐겨찾기에 저장됨",
    "title_failing_mark": "이 방송을 고장으로 표시 (이 브라우저에만)",
    "title_failing_retry": "이 방송 다시 시도 — 재생되면 표시가 지워집니다",
    "title_dismiss": "이 표시 지우기",
    "title_hide": "이 브라우저에서만 숨기기",
    "btn_play": "재생",
    "btn_playing": "재생 중",
    "btn_retry": "다시 시도",
    "btn_failing": "고장",
    "btn_hide": "숨기기",
    "btn_unhide": "표시",
    "btn_dismiss": "무시",
    "confirm_clear": "이 페이지가 이 브라우저에 저장한 모든 항목(즐겨찾기, 고장 표시, 숨긴 방송, 언어, 자동 재생)을 지울까요? 되돌릴 수 없습니다.",
    "radios_found": "방송 {n}개 찾음",
    "page_prev": "이전",
    "page_next": "다음",
    "page_of": "{pages}페이지 중 {page}페이지",
    "pager_label": "목록 페이지",
    "live_in": "{time} 후 새벽 2시에 다시 방송",
    "duration_h": "{h}시간",
    "duration_hm": "{h}시간 {m}분",
    "duration_m": "{m}분",
    "footer_repo": "GitHub 소스 코드"
  },
  "ja": {
    "meta_description": "現地時間が午前2時ごろの場所から流れるライブ・ラジオ。",
    "tagline": "現地時間が午前2時から3時の場所のラジオ。",
    "language_label": "言語",
    "autoplay": "自動再生",
    "autoplay_hint": "訪問時にランダムな局を再生し、リスト更新時にもう一度再生します。",
    "autoplay_blocked": "ブラウザが音声をブロックしました — 開始を押して聴いてください。",
    "autoplay_start": "聴きはじめる",
    "on_air_now": "いま放送中",
    "another_station": "別の局",
    "empty_list": "いまカタログの中に午前2時の場所はありません。少ししてからもう一度お試しください。",
    "credit": "ストリームは {site} コミュニティが提供しています。ここでは何も録音されず、音声は各局から直接再生されます。",
    "storage_summary": "データはどこに保存されますか？",
    "storage_body": "お気に入り（★）、非表示にした局、「不具合」の印、言語、自動再生の設定はこのブラウザにだけ保存され、サーバーには送られません。ブラウジングデータを消去したり、別のブラウザや端末、別のアドレス（localhost と 127.0.0.1）、プライベートウィンドウを使うと空の状態から始まります。 「保存データを消去」ボタンですべて消去できます。",
    "clear_saved": "保存データを消去",
    "status_connecting": "接続中…",
    "status_on_air": "放送中。",
    "status_buffering": "バッファリング中…",
    "status_stalled": "ストリームが止まりました — 別の局をお試しください。",
    "status_error": "このストリームは再生できませんでした。別の局をお試しください。",
    "show_hidden": "非表示 {n}件を表示",
    "hide_hidden": "非表示 {n}件を隠す",
    "favorites_only": "★のみ（{n}）",
    "show_all": "すべて表示",
    "empty_favorites": "お気に入りは今カタログにありません。",
    "empty_hidden": "この時間の局はすべて非表示です — 上のボタンで表示してください。",
    "updates_now": "まもなく更新",
    "updates_in": "{n}分後に更新",
    "notify_updating_now": "局のリストを更新しています…",
    "notify_updating_in": {
      "one": "局のリストは {n} 分後に更新されます",
      "other": "局のリストは {n} 分後に更新されます"
    },
    "rollover_notice": "{name}: 現地は午前3時になりました — 新しいリストを始めます。",
    "failing_you_marked": "不具合 — {age}に印を付けました。",
    "failing_aged": "{age}に失敗 — いつでも再試行できます。",
    "age_just_now": "たったいま",
    "age_minutes": "{n}分前",
    "age_hours": "{n}時間前",
    "age_days": {
      "one": "{n}日前",
      "other": "{n}日前"
    },
    "catalog_meta": "カタログの局数 {n}",
    "catalog_meta_skipped": "（タイムゾーン不明 {n}局）",
    "catalog_meta_built": "、{date} 作成。",
    "catalog_error": "カタログを読み込めませんでした（{error}）。まもなく再試行します…",
    "stored_counts": "このブラウザに保存済み：{favorites} · {failing} · {hidden}。",
    "count_favorites": {
      "one": "お気に入り {n}",
      "other": "お気に入り {n}"
    },
    "count_failing": "不具合 {n}",
    "count_hidden": "非表示 {n}",
    "title_fav_save": "お気に入りに保存（このブラウザのみ）",
    "title_fav_saved": "お気に入りに保存済み — クリックで解除",
    "title_fav_remove": "お気に入りから外す",
    "title_star_saved": "お気に入りに保存済み",
    "title_failing_mark": "この局を不具合として記録（このブラウザのみ）",
    "title_failing_retry": "この局を再試行 — 再生できれば印は消えます",
    "title_dismiss": "この印を消す",
    "title_hide": "このブラウザでのみ非表示",
    "btn_play": "再生",
    "btn_playing": "再生中",
    "btn_retry": "再試行",
    "btn_failing": "不具合",
    "btn_hide": "隠す",
    "btn_unhide": "表示",
    "btn_dismiss": "解除",
    "confirm_clear": "このページがこのブラウザに保存したもの（お気に入り、不具合の印、非表示の局、言語、自動再生）をすべて消去しますか？元に戻せません。",
    "radios_found": "{n}局見つかりました",
    "page_prev": "前へ",
    "page_next": "次へ",
    "page_of": "{page} / {pages} ページ",
    "pager_label": "リストのページ",
    "live_in": "{time}後に午前2時で復活",
    "duration_h": "{h}時間",
    "duration_hm": "{h}時間{m}分",
    "duration_m": "{m}分",
    "footer_repo": "GitHub のソースコード"
  },
  "ru": {
    "meta_description": "Прямое радио из мест, где сейчас около 2:00 ночи.",
    "tagline": "Радио из мест, где местное время — между 2:00 и 3:00 ночи.",
    "language_label": "Язык",
    "autoplay": "Автовоспроизведение",
    "autoplay_hint": "Включает случайную станцию при заходе и снова при обновлении списка.",
    "autoplay_blocked": "Браузер заблокировал звук — нажмите «Начать», чтобы слушать.",
    "autoplay_start": "Начать слушать",
    "on_air_now": "Сейчас в эфире",
    "another_station": "Другая станция",
    "empty_list": "Сейчас нигде в каталоге нет 2:00 ночи. Загляните чуть позже.",
    "credit": "Трансляции предоставляет сообщество {site}. Здесь ничего не записывается; звук идёт напрямую с каждой станции.",
    "storage_summary": "Где хранятся мои данные?",
    "storage_body": "Избранное (★), скрытые станции, пометки «Не работает», язык и настройка автовоспроизведения хранятся только в этом браузере — никогда на сервере. Если очистить данные браузера, открыть сайт в другом браузере или на другом устройстве, по другому адресу (localhost или 127.0.0.1) или в приватном окне, всё начнётся с пустого места. Кнопка «Очистить» удаляет всё это.",
    "clear_saved": "Очистить сохранённые данные",
    "status_connecting": "Подключение…",
    "status_on_air": "В эфире.",
    "status_buffering": "Буферизация…",
    "status_stalled": "Поток прервался — попробуйте другую станцию.",
    "status_error": "Не удалось воспроизвести этот поток. Попробуйте другую станцию.",
    "show_hidden": "Показать скрытые ({n})",
    "hide_hidden": "Спрятать скрытые ({n})",
    "favorites_only": "Только ★ ({n})",
    "show_all": "Показать все",
    "empty_favorites": "Ваших станций из избранного сейчас нет в каталоге.",
    "empty_hidden": "Все станции этого часа скрыты — нажмите кнопку выше, чтобы их показать.",
    "updates_now": "обновляется сейчас",
    "updates_in": "обновление через {n} мин",
    "notify_updating_now": "Список станций обновляется…",
    "notify_updating_in": {
      "one": "Список станций обновится через {n} минуту",
      "few": "Список станций обновится через {n} минуты",
      "many": "Список станций обновится через {n} минут",
      "other": "Список станций обновится через {n} минуты"
    },
    "rollover_notice": "{name}: там уже 3:00 ночи — начинаем новый список.",
    "failing_you_marked": "Не работает — вы отметили {age}.",
    "failing_aged": "Не работало {age} — можно попробовать снова когда угодно.",
    "age_just_now": "только что",
    "age_minutes": "{n} мин назад",
    "age_hours": "{n} ч назад",
    "age_days": {
      "one": "{n} день назад",
      "few": "{n} дня назад",
      "many": "{n} дней назад",
      "other": "{n} дня назад"
    },
    "catalog_meta": "{n} станций в каталоге",
    "catalog_meta_skipped": " ({n} без пригодного часового пояса)",
    "catalog_meta_built": ", собрано {date}.",
    "catalog_error": "Не удалось загрузить каталог ({error}). Скоро повторим попытку…",
    "stored_counts": "Сохранено в этом браузере: {favorites} · {failing} · {hidden}.",
    "count_favorites": {
      "one": "{n} в избранном",
      "few": "{n} в избранном",
      "many": "{n} в избранном",
      "other": "{n} в избранном"
    },
    "count_failing": "{n} не работает",
    "count_hidden": "{n} скрыто",
    "title_fav_save": "В избранное (только в этом браузере)",
    "title_fav_saved": "В избранном — нажмите, чтобы убрать",
    "title_fav_remove": "Убрать из избранного",
    "title_star_saved": "В избранном",
    "title_failing_mark": "Отметить станцию как неработающую (только в этом браузере)",
    "title_failing_retry": "Попробовать снова — если заиграет, пометка снимется",
    "title_dismiss": "Убрать пометку",
    "title_hide": "Скрыть только в этом браузере",
    "btn_play": "Слушать",
    "btn_playing": "Играет",
    "btn_retry": "Ещё раз",
    "btn_failing": "Не работает",
    "btn_hide": "Скрыть",
    "btn_unhide": "Вернуть",
    "btn_dismiss": "Убрать",
    "confirm_clear": "Удалить всё, что эта страница сохранила в этом браузере: избранное, пометки о неработающих станциях, скрытые станции, язык и автовоспроизведение? Отменить нельзя.",
    "radios_found": "Найдено станций: {n}",
    "page_prev": "Назад",
    "page_next": "Далее",
    "page_of": "Страница {page} из {pages}",
    "pager_label": "Страницы списка",
    "live_in": "Снова в 2:00 через {time}",
    "duration_h": "{h} ч",
    "duration_hm": "{h} ч {m} мин",
    "duration_m": "{m} мин",
    "footer_repo": "Исходный код на GitHub"
  }
}

const DEFAULT_LANGUAGE = 'en';

let current = DEFAULT_LANGUAGE;

const pluralRules = new Map();

function rulesFor(code) {
  if (!pluralRules.has(code)) {
    let rules = null;
    try {
      rules = new Intl.PluralRules(code);
    } catch (err) {
      rules = null; // unknown locale: fall back to the "other" form
    }
    pluralRules.set(code, rules);
  }
  return pluralRules.get(code);
}

export function isSupported(code) {
  return Object.prototype.hasOwnProperty.call(MESSAGES, code);
}

// detectLanguage takes the browser's preferred tags and returns the first
// supported primary subtag, e.g. "pt-BR" -> "pt"; English is the default.
export function detectLanguage(tags) {
  const list = Array.isArray(tags) && tags.length ? tags : [DEFAULT_LANGUAGE];
  for (const tag of list) {
    const primary = String(tag).toLowerCase().split('-')[0];
    if (isSupported(primary)) return primary;
  }
  return DEFAULT_LANGUAGE;
}

export function language() {
  return current;
}

export function setLanguage(code) {
  current = isSupported(code) ? code : DEFAULT_LANGUAGE;
  return current;
}

function lookup(code, key) {
  const table = MESSAGES[code] || MESSAGES[DEFAULT_LANGUAGE];
  return table[key];
}

function fill(template, params) {
  if (!params) return template;
  return template.replace(/\{(\w+)\}/g, (match, name) =>
    Object.prototype.hasOwnProperty.call(params, name) ? String(params[name]) : match,
  );
}

// t resolves a message in the active language, falling back to English and then
// to the key itself, so a missing string is visible but never blank. A message
// may be an object of plural forms; t picks the form from params.n with
// Intl.PluralRules (Russian needs "one"/"few"/"many"/"other").
export function t(key, params) {
  let value = lookup(current, key);
  if (value === undefined) value = lookup(DEFAULT_LANGUAGE, key);
  if (value === undefined) return key;

  if (typeof value === 'object' && value !== null) {
    const count = params && typeof params.n === 'number' ? params.n : 0;
    const rules = rulesFor(current);
    const category = rules ? rules.select(count) : 'other';
    value = value[category] ?? value.other ?? value.one ?? '';
  }
  return fill(String(value), params);
}

// translateDocument fills every [data-i18n], [data-i18n-title] and
// [data-i18n-aria-label] element in place, keeps the meta description current
// and sets <html lang> so screen readers follow the chosen language.
export function translateDocument(root = document) {
  for (const node of root.querySelectorAll('[data-i18n]')) {
    node.textContent = t(node.dataset.i18n);
  }
  for (const node of root.querySelectorAll('[data-i18n-title]')) {
    node.title = t(node.dataset.i18nTitle);
  }
  for (const node of root.querySelectorAll('[data-i18n-aria-label]')) {
    node.setAttribute('aria-label', t(node.dataset.i18nAriaLabel));
  }
  const meta = root.querySelector('meta[name="description"]');
  if (meta) meta.setAttribute('content', t('meta_description'));
  document.documentElement.lang = current;
}
