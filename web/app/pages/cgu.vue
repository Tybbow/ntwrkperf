<script setup lang="ts">
// Conditions générales d'utilisation du site public.
const { locale } = useI18n()
const french = computed(() => locale.value === 'fr')
useSeoPage({
  title: () => (french.value ? 'Conditions générales d\'utilisation · ntwrkperf' : 'Terms of use · ntwrkperf'),
  description: () => (french.value ? 'Les règles d\'utilisation du site ntwrkperf : accès gratuit, usage de l\'API, abonnement aux alertes, responsabilité et droit applicable.' : 'The rules for using the ntwrkperf site: free access, use of the API, alert subscription, liability and governing law.'),
  path: '/cgu',
})
</script>

<template>
  <LegalDoc v-if="french" title="Conditions générales d'utilisation" intro="Les règles à respecter pour utiliser ce site et son API publique.">
    <section>
      <h2 class="section-title">1. Objet</h2>
      <p>
        Les présentes conditions encadrent l’utilisation du site ntwrkperf, qui affiche en continu la disponibilité et les
        temps de réponse de sites web et d’API, et propose d’être prévenu par e-mail de leurs pannes. Utiliser le site vaut
        acceptation de ces conditions.
      </p>
    </section>

    <section>
      <h2 class="section-title">2. Accès au site</h2>
      <p>
        La consultation est libre et gratuite, sans compte. L’abonnement aux alertes demande une adresse e-mail valide, que
        vous devez confirmer. L’éditeur peut modifier, suspendre ou arrêter tout ou partie du site à tout moment, sans
        préavis, notamment pour une maintenance.
      </p>
    </section>

    <section>
      <h2 class="section-title">3. Ce que vous vous engagez à faire, ou à ne pas faire</h2>
      <ul>
        <li>ne pas perturber le fonctionnement du site, ni tenter d’accéder à ce qui n’est pas public (espace d’administration, données d’autrui).</li>
        <li>ne pas interroger l’API de façon excessive : un appel par page affichée suffit, le site se met à jour toutes les 30 secondes.</li>
        <li>ne pas inscrire l’adresse e-mail d’une autre personne.</li>
        <li>ne pas utiliser le site pour un usage illicite ou contraire aux droits d’un tiers.</li>
      </ul>
      <p>L’éditeur peut bloquer l’accès à toute personne qui ne respecterait pas ces règles.</p>
    </section>

    <section>
      <h2 class="section-title">4. Les mesures</h2>
      <p>
        Les mesures viennent d’un seul point du réseau, le serveur qui héberge ce site, et ne reflètent donc pas
        nécessairement ce que vit un visiteur situé ailleurs. Une panne est déclarée après plusieurs échecs de suite : elle
        peut donc être signalée avec un léger retard, ou une brève interruption passer inaperçue. Ces informations sont
        indicatives. Elles ne remplacent ni un contrat de supervision, ni un engagement de niveau de service.
      </p>
    </section>

    <section>
      <h2 class="section-title">5. Responsabilité</h2>
      <p>
        Le site est fourni « en l’état », sans garantie de disponibilité ni d’exactitude. L’éditeur ne peut être tenu
        responsable des dommages résultant de l’usage du site ou de l’impossibilité de l’utiliser, ni d’une alerte qui
        n’aurait pas été envoyée ou reçue (e-mail non délivré, filtré comme indésirable, panne du service de messagerie).
        Ne comptez pas sur ce site comme seul moyen de surveiller un service critique.
      </p>
    </section>

    <section>
      <h2 class="section-title">6. Propriété intellectuelle</h2>
      <p>
        Le code du logiciel est publié sous licence GNU AGPL 3.0 (<a :href="LEGAL.repo" target="_blank" rel="noopener">code source</a>) : une version modifiée, distribuée ou proposée en ligne, doit publier son code source sous la même licence.
        Les textes, le logo et la présentation de ce site restent la propriété de leur auteur. Les noms et marques des sites
        surveillés appartiennent à leurs titulaires.
      </p>
    </section>

    <section>
      <h2 class="section-title">7. Données personnelles</h2>
      <p>
        Le traitement des données personnelles est décrit dans la page
        <NuxtLinkLocale to="/confidentialite">Confidentialité</NuxtLinkLocale>.
      </p>
    </section>

    <section>
      <h2 class="section-title">8. Retrait d’un site surveillé</h2>
      <p>
        Le responsable d’un site surveillé ici qui souhaite qu’il ne le soit plus peut le demander par e-mail à
        <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a> : l’adresse est retirée dans les meilleurs délais.
      </p>
    </section>

    <section>
      <h2 class="section-title">9. Comptes et espaces personnels</h2>
      <p>
        Le site peut proposer des comptes : création par adresse e-mail, ou connexion par un compte Google ou Microsoft. Vous restez responsable
        de votre mot de passe et de ce que fait votre compte. Chaque compte dispose d’un espace où il ajoute ses propres URL, dans la limite
        affichée dans « Mes URL ».
      </p>
      <ul>
        <li>vous ne surveillez que des adresses publiques dont vous avez le droit d’interroger le service. Les adresses internes sont refusées.</li>
        <li>une URL rendue publique est visible de tous les visiteurs, avec ses mesures : ne rendez publique que ce que vous acceptez de montrer.</li>
        <li>les personnes que vous invitez dans votre espace y lisent vos URL, ou les gèrent si vous les faites admin. Vous en répondez.</li>
        <li>l’éditeur peut masquer ou supprimer une URL, et suspendre ou supprimer un compte, en cas d’abus ou de contenu illicite.</li>
      </ul>
      <p>Vous pouvez supprimer votre compte à tout moment depuis « Mon compte » : l’espace, ses URL et leurs mesures sont alors effacés.</p>
    </section>

    <section>
      <h2 class="section-title">10. Modification des conditions</h2>
      <p>
        L’éditeur peut modifier ces conditions. La version en vigueur est celle affichée sur cette page, avec sa date de
        dernière mise à jour.
      </p>
    </section>

    <section>
      <h2 class="section-title">11. Droit applicable et litiges</h2>
      <p>
        Ces conditions sont soumises au droit français. En cas de litige, une solution amiable est recherchée d’abord, par
        e-mail à <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a>. À défaut, les tribunaux français sont compétents.
      </p>
    </section>
  </LegalDoc>
  <LegalDoc v-else title="Terms of use" intro="The rules to follow to use this site and its public API.">
    <section>
      <h2 class="section-title">1. Purpose</h2>
      <p>
        These terms govern the use of the ntwrkperf site, which continuously shows the availability and response times
        of websites and APIs, and offers to warn you by email when they go down. Using the site means accepting these
        terms.
      </p>
    </section>

    <section>
      <h2 class="section-title">2. Access to the site</h2>
      <p>
        Browsing is free and open, with no account. Subscribing to alerts requires a valid email address, which you
        must confirm. The publisher may change, suspend or stop all or part of the site at any time, without
        notice, in particular for maintenance.
      </p>
    </section>

    <section>
      <h2 class="section-title">3. What you agree to do, or not to do</h2>
      <ul>
        <li>not to disrupt the operation of the site, nor try to access what is not public (administration area, other people's data).</li>
        <li>not to query the API excessively: one call per page displayed is enough, the site updates every 30 seconds.</li>
        <li>not to register another person's email address.</li>
        <li>not to use the site for an unlawful purpose or one that infringes the rights of a third party.</li>
      </ul>
      <p>The publisher may block access for anyone who does not follow these rules.</p>
    </section>

    <section>
      <h2 class="section-title">4. The measurements</h2>
      <p>
        The measurements come from a single point of the network, the server that hosts this site, and therefore do not
        necessarily reflect what a visitor located elsewhere experiences. An outage is declared after several failures in a row: it
        may therefore be reported with a slight delay, or a brief interruption may go unnoticed. This information is
        indicative. It replaces neither a monitoring contract nor a service level commitment.
      </p>
    </section>

    <section>
      <h2 class="section-title">5. Liability</h2>
      <p>
        The site is provided “as is”, with no guarantee of availability or accuracy. The publisher cannot be held
        liable for damage resulting from the use of the site or the inability to use it, nor for an alert that
        was not sent or received (email not delivered, filtered as spam, mail service outage).
        Do not rely on this site as the only way to monitor a critical service.
      </p>
    </section>

    <section>
      <h2 class="section-title">6. Intellectual property</h2>
      <p>
        The software code is published under the GNU AGPL 3.0 licence (<a :href="LEGAL.repo" target="_blank" rel="noopener">source code</a>): a modified version, distributed or offered online, must publish its source code under the same licence.
        The texts, the logo and the presentation of this site remain the property of their author. The names and trademarks of the monitored
        sites belong to their owners.
      </p>
    </section>

    <section>
      <h2 class="section-title">7. Personal data</h2>
      <p>
        The processing of personal data is described on the
        <NuxtLinkLocale to="/confidentialite">Privacy</NuxtLinkLocale> page.
      </p>
    </section>

    <section>
      <h2 class="section-title">8. Removing a monitored site</h2>
      <p>
        The person in charge of a site monitored here who wants it to stop being monitored can ask by email at
        <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a>: the address is removed as soon as possible.
      </p>
    </section>

    <section>
      <h2 class="section-title">9. Accounts and personal spaces</h2>
      <p>
        The site may offer accounts: creation by email address, or sign-in with a Google or Microsoft account. You remain responsible for
        your password and for what your account does. Each account has a space where it adds its own URLs, within the limit shown in
        “My URLs”.
      </p>
      <ul>
        <li>you only monitor public addresses whose service you have the right to query. Internal addresses are refused.</li>
        <li>a URL made public is visible to all visitors, with its measurements: only make public what you accept to show.</li>
        <li>the people you invite to your space read your URLs there, or manage them if you make them admin. You answer for them.</li>
        <li>the publisher may hide or delete a URL, and suspend or delete an account, in case of abuse or unlawful content.</li>
      </ul>
      <p>You can delete your account at any time from “My account”: the space, its URLs and their measurements are then erased.</p>
    </section>

    <section>
      <h2 class="section-title">10. Changes to the terms</h2>
      <p>
        The publisher may change these terms. The version in force is the one shown on this page, with its date of
        last update.
      </p>
    </section>

    <section>
      <h2 class="section-title">11. Governing law and disputes</h2>
      <p>
        These terms are governed by French law. In case of dispute, an amicable solution is sought first, by
        email at <a :href="`mailto:${LEGAL.email}`">{{ LEGAL.email }}</a>. Failing that, the French courts have jurisdiction.
      </p>
    </section>
  </LegalDoc>
</template>
