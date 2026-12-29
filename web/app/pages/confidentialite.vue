<script setup lang="ts">
// Politique de confidentialité : ce que le site collecte, pourquoi, combien de temps, et comment exercer ses droits.
const { locale } = useI18n()
const french = computed(() => locale.value === 'fr')
useSeoPage({
  title: () => (french.value ? 'Politique de confidentialité · ntwrkperf' : 'Privacy policy · ntwrkperf'),
  description: () => (french.value ? 'Les données personnelles que ntwrkperf traite (adresse mail des alertes, journaux techniques, préférences d\'affichage), leur durée de conservation et vos droits.' : 'The personal data ntwrkperf processes (alert email address, technical logs, display preferences), how long it is kept and your rights.'),
  path: '/confidentialite',
})
</script>

<template>
  <LegalDoc v-if="french" title="Confidentialité" intro="Ce que ce site sait de vous, pourquoi, pendant combien de temps, et comment le faire corriger ou effacer.">
    <section>
      <h2 class="section-title">1. Responsable du traitement</h2>
      <p>
        Le responsable du traitement est {{ LEGAL.publisher }}, éditeur du site (voir les
        <NuxtLinkLocale to="/mentions-legales">mentions légales</NuxtLinkLocale>). Contact :
        <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a>.
      </p>
    </section>

    <section>
      <h2 class="section-title">2. Ce qui est traité, et pourquoi</h2>
      <ul>
        <li>
          <strong>Votre adresse e-mail, si vous vous abonnez aux alertes.</strong> Elle sert uniquement à vous envoyer un e-mail
          quand un domaine suivi tombe en panne, puis quand il est rétabli. Base légale : votre consentement. Rien n’est
          envoyé tant que vous n’avez pas confirmé l’abonnement par le lien reçu par mail. La langue dans laquelle vous vous
          êtes abonné est gardée avec elle, pour écrire les e-mails dans cette langue.
        </li>
        <li>
          <strong>Votre compte, si vous en créez un.</strong> Adresse e-mail, empreinte de votre mot de passe (jamais le mot de passe), date de dernière
          connexion, et les URL que vous ajoutez dans votre espace avec leurs mesures. Si vous vous connectez avec Google ou Microsoft, nous recevons
          seulement votre adresse, un identifiant propre à ce fournisseur et l’indication que l’adresse est vérifiée : le fournisseur sait que vous
          vous connectez ici, et reste soumis à sa propre politique. Si vous créez des clés d’API, le serveur garde leur nom, leur empreinte (jamais la clé) et les dates de création et de dernière utilisation.
          Base légale : l’exécution du service que vous demandez.
        </li>
        <li>
          <strong>Des journaux techniques du serveur</strong> (adresse IP, date, page demandée), tenus par l’hébergement pour
          la sécurité et le bon fonctionnement du site. Base légale : l’intérêt légitime de l’éditeur à protéger son service.
          Ils sont conservés pour une durée limitée.
        </li>
        <li>
          <strong>Des préférences d’affichage dans votre navigateur</strong> (voir le point 4), sans lien avec votre identité.
        </li>
      </ul>
      <p>
        Les mesures de disponibilité et de temps de réponse portent sur des sites web, pas sur des personnes : elles ne
        contiennent aucune donnée personnelle de visiteur.
      </p>
    </section>

    <section>
      <h2 class="section-title">3. Durée de conservation</h2>
      <p>
        Votre compte, votre espace et ses mesures sont conservés jusqu’à ce que vous les supprimiez (« Mon compte » supprime tout, y compris vos abonnements aux alertes). Une adresse e-mail est conservée tant que l’abonnement existe. Chaque e-mail d’alerte contient un lien pour se
        désabonner. Le désabonnement supprime l’adresse. Vous pouvez aussi demander sa suppression par mail.
      </p>
    </section>

    <section>
      <h2 class="section-title">4. Cookies et stockage dans le navigateur</h2>
      <p>
        Le site n’utilise ni traceur, ni mesure d’audience, ni publicité, ni service tiers : les polices et les scripts sont
        servis par le site lui-même. Il enregistre seulement, dans votre navigateur :
      </p>
      <ul>
        <li>trois cookies de préférence, <code>monitoring-vue</code> (liste, grille, ruche, favicons ou carte), <code>monitoring-par</code> (nombre de lignes par page) et <code>lang</code> (la langue choisie), conservés un an.</li>
        <li>dans le stockage local, la liste des notifications que vous avez déjà lues.</li>
        <li>si vous avez un compte, un cookie de session (<code>ntwrkperf_session</code>) qui vous garde connecté 12 heures, et pendant une connexion Google ou Microsoft un cookie temporaire de 10 minutes qui lie le retour à votre navigateur. Ils sont nécessaires à la connexion.</li>
      </ul>
      <p>
        Ces données ne quittent pas votre navigateur pour être analysées et ne servent à aucun suivi : elles sont
        strictement nécessaires au confort d’affichage que vous avez choisi, et ne demandent donc pas de bandeau de consentement.
        Vous pouvez les effacer à tout moment depuis les réglages de votre navigateur.
      </p>
    </section>

    <section>
      <h2 class="section-title">5. Destinataires</h2>
      <p>
        Vos données ne sont ni vendues, ni cédées. Elles sont traitées par l’éditeur et hébergées chez
        {{ LEGAL.host.name }}. Les e-mails d’alerte sont envoyés depuis ce même hébergement. Les URL que vous rendez publiques, et leurs mesures, sont visibles de tous les visiteurs. Les autres ne sont vues que des personnes que vous invitez dans votre espace.
      </p>
    </section>

    <section>
      <h2 class="section-title">6. Vos droits</h2>
      <p>
        Vous pouvez demander l’accès à vos données, leur rectification, leur effacement, la limitation de leur traitement,
        vous y opposer, et retirer votre consentement à tout moment. Écrivez à
        <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a> : une réponse vous est donnée dans un délai d’un mois.
        Si vous estimez que vos droits ne sont pas respectés, vous pouvez saisir la
        <a href="https://www.cnil.fr/" target="_blank" rel="noopener">CNIL</a>.
      </p>
    </section>

    <section>
      <h2 class="section-title">7. Modifications</h2>
      <p>
        Cette page peut évoluer, par exemple si une fonction du site traite de nouvelles données. La date de dernière mise
        à jour est indiquée en haut de page.
      </p>
    </section>
  </LegalDoc>
  <LegalDoc v-else title="Privacy" intro="What this site knows about you, why, for how long, and how to have it corrected or erased.">
    <section>
      <h2 class="section-title">1. Data controller</h2>
      <p>
        The data controller is {{ LEGAL.publisher }}, publisher of the site (see the
        <NuxtLinkLocale to="/mentions-legales">legal notice</NuxtLinkLocale>). Contact:
        <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a>.
      </p>
    </section>

    <section>
      <h2 class="section-title">2. What is processed, and why</h2>
      <ul>
        <li>
          <strong>Your email address, if you subscribe to alerts.</strong> It is used only to send you an email
          when a followed domain goes down, then when it is restored. Legal basis: your consent. Nothing is
          sent until you have confirmed the subscription through the link received by email. The language you
          subscribed in is kept with it, so that emails are written in that language.
        </li>
        <li>
          <strong>Your account, if you create one.</strong> Email address, a fingerprint of your password (never the password), the date of your
          last sign-in, and the URLs you add to your space with their measurements. If you sign in with Google or Microsoft, we only receive your
          address, an identifier specific to that provider and the indication that the address is verified: the provider knows that you sign in
          here, and remains subject to its own policy. If you create API keys, the server keeps their name, their fingerprint (never the key) and the dates they were created and last used.
          Legal basis: performing the service you request.
        </li>
        <li>
          <strong>Technical server logs</strong> (IP address, date, page requested), kept by the host for
          the security and proper operation of the site. Legal basis: the publisher's legitimate interest in protecting its service.
          They are kept for a limited time.
        </li>
        <li>
          <strong>Display preferences in your browser</strong> (see point 4), unrelated to your identity.
        </li>
      </ul>
      <p>
        The availability and response time measurements concern websites, not people: they
        contain no personal data of visitors.
      </p>
    </section>

    <section>
      <h2 class="section-title">3. Retention period</h2>
      <p>
        Your account, your space and its measurements are kept until you delete them (“My account” deletes everything, including your alert subscriptions). An email address is kept as long as the subscription exists. Each alert email contains a link to
        unsubscribe. Unsubscribing deletes the address. You can also ask for its deletion by email.
      </p>
    </section>

    <section>
      <h2 class="section-title">4. Cookies and browser storage</h2>
      <p>
        The site uses no tracker, no audience measurement, no advertising and no third-party service: fonts and scripts are
        served by the site itself. It only stores, in your browser:
      </p>
      <ul>
        <li>three preference cookies, <code>monitoring-vue</code> (list, grid, honeycomb, favicons or map), <code>monitoring-par</code> (number of rows per page) and <code>lang</code> (the language you chose), kept for one year.</li>
        <li>in local storage, the list of notifications you have already read.</li>
        <li>if you have an account, a session cookie (<code>ntwrkperf_session</code>) that keeps you signed in for 12 hours, and during a Google or Microsoft sign-in a temporary 10-minute cookie that ties the return to your browser. They are necessary for signing in.</li>
      </ul>
      <p>
        This data does not leave your browser to be analysed and is not used for any tracking: it is
        strictly necessary for the display comfort you chose, and therefore does not require a consent banner.
        You can erase it at any time from your browser settings.
      </p>
    </section>

    <section>
      <h2 class="section-title">5. Recipients</h2>
      <p>
        Your data is neither sold nor transferred. It is processed by the publisher and hosted at
        {{ LEGAL.host.name }}. Alert emails are sent from this same host. The URLs you make public, and their measurements, are visible to all visitors. The others are seen only by the people you invite to your space.
      </p>
    </section>

    <section>
      <h2 class="section-title">6. Your rights</h2>
      <p>
        You can ask for access to your data, its rectification, its erasure, the restriction of its processing,
        object to it, and withdraw your consent at any time. Write to
        <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a>: you will get an answer within one month.
        If you believe your rights are not respected, you can lodge a complaint with the
        <a href="https://www.cnil.fr/" target="_blank" rel="noopener">CNIL</a>.
      </p>
    </section>

    <section>
      <h2 class="section-title">7. Changes</h2>
      <p>
        This page may change, for example if a function of the site processes new data. The date of the last
        update is shown at the top of the page.
      </p>
    </section>
  </LegalDoc>
</template>
