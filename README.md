# GitHub Docker actions

Actions **Docker natives** (`runs.using: docker`) pour les contrôles, le lint,
les opérations OCI et les cycles de release. L'action Buildah utilise un lanceur
composite avec le profil Docker qualifié sur les runners hébergés.
Les opérations ne requièrent pas de montage explicite du socket moteur ; le runner
Docker GitHub peut néanmoins le monter implicitement. Aucune installation de
Buildah/Skopeo/Syft/Grype/Cosign sur le runner consommateur. Le lanceur Buildah
utilise Docker et Python 3, présents sur les runners Ubuntu GitHub.

## Catalogue consommateur

Voir le [guide de migration des composants](docs/component-topology.md) pour
la qualification des contrôleurs, les trois workflows et la publication ORAS.

Le dépôt `tdesaules/skills` inaugure deux interfaces : une [composite](composites/README.md)
par job et des [steps Docker](steps/README.md) spécialisées. Les workflows des
consommateurs gardent le graphe, les sélections, les permissions et les runners.
Les anciens chemins restent disponibles. Les composites référencent les images
GHCR qualifiées sur AMD64 et ARM64 par leur digest, sans compilation chez les
consommateurs. Pousser les commits du catalogue sans squash avant les consommateurs.

## État du premier lot

La [politique actuelle](docs/ci-policy-transition.md) privilégie `scratch` pour
les outils autonomes et autorise les distributions maintenues pour les builders
complets. Les rapports sécurité sont consultatifs ; les tests fonctionnels,
l'intégrité des artefacts et la publication restent bloquants. La qualification
locale du [builder KAS Fedora](docs/pantavisor-fedora-qualification.md) est distincte
de sa publication et de l'activation des consommateurs.

La [migration Pantavisor](docs/pantavisor-migration.md) ajoute les actions KAS,
composants, QEMU et releases indépendantes. Le
[guide de push et d'activation](docs/pantavisor-push-guide.md) distingue les
changements locaux, la qualification hébergée et les références publiées.

Ce lot implémente les dix opérations OCI, dix images finales `scratch`, le
bootstrap local, les tests et le workflow de qualification/publication bootstrap.
Les variantes `linux/amd64` et `linux/arm64` sont obligatoires pour publier : le
workflow les construit et les teste sur deux runners natifs.

Les dix images spécialisées `oci-<action>` sont publiées et signées sur GHCR.
Les vingt variantes AMD64/ARM64 ont passé les tests et scans ; les actions
référencent les index publiés par digest. Voir la
[publication 39051866118](https://github.com/tdesaules/github-actions/actions/runs/39051866118).
GHCR utilise des tags techniques `sha256-…` pour découvrir les signatures
Cosign ; aucun tag OCI SemVer n'est créé.

Voir [les résultats de validation](docs/validation.md),
[l'amorçage](docs/bootstrap.md) et [les prérequis](docs/runners.md).
La [migration vers les images spécialisées](docs/action-images.md) décrit
le nouveau contrat et son état de qualification.

## Actions

| Action | Image / commande | Sortie principale |
|---|---|---|
| [`oci/build-image`](steps/oci/build-image/README.md) | Buildah `bud`, puis `push` vers une archive | Archive OCI et SHA-256 du fichier |
| [`oci/export-image`](steps/oci/export-image/README.md) | Skopeo `copy --all --preserve-digests` | Archive OCI |
| [`oci/import-image`](steps/oci/import-image/README.md) | Skopeo `copy --all --preserve-digests` | Layout OCI |
| [`oci/publish-image`](steps/oci/publish-image/README.md) | Skopeo `copy --all --preserve-digests` | Image publiée |
| [`oci/get-image-digest`](steps/oci/get-image-digest/README.md) | Skopeo `inspect --raw` | Digest du manifeste/index |
| [`oci/merge-image-index`](steps/oci/merge-image-index/README.md) | Assemblage Go et Skopeo `copy` | Index AMD64 + ARM64 publié par digest |
| [`oci/new-image-signature`](steps/oci/new-image-signature/README.md) | Cosign `sign` | Signature par digest |
| [`oci/test-image-signature`](steps/oci/test-image-signature/README.md) | Cosign `verify` | Rapport JSON |
| [`security/new-sbom`](steps/security/new-sbom/README.md) | Syft `scan` | SPDX JSON ou CycloneDX JSON |
| [`security/test-vulnerabilities`](steps/security/test-vulnerabilities/README.md) | Grype `sbom:` | Rapport JSON ; mode `none` dans le catalogue |

Chaque `action.yml` documente l'intégralité des inputs et outputs. Les arguments
sont construits sans shell et sans `eval`. Chaque image exécute une opération
fixe ; les inputs sont transmis sous forme `--nom=valeur` via `runs.args` (ou le
lanceur Buildah). Priorité : argument explicite, variable `INPUT_<NOM>`, défaut
du programme. Un argument vide explicite remplace aussi la variable d'environnement.

## Structure

```text
.github/workflows/development.yaml  # branches et tags
.github/workflows/release.yaml      # préparation manuelle sur main
.github/workflows/maintenance.yaml  # maintenance planifiée ou manuelle
steps/<famille>/<action>/   # action.yml, Containerfile, main.go, tests et version
composites/<domaine>/       # assemblages versionnés et distribués via ORAS
shared/runtime/            # utilitaires Go, tests, collecte des dépendances
scripts/                   # orchestration Python, découverte et publication
tests/unit/                # sélection, versions, agrégation, reprise
taskfile.yml               # commandes locales
docs/                      # architecture, prérequis, amorçage et résultats
```

Pas de catalogue central : découverte des `action.yml` et `Containerfile`. Les
versions amont et les digests sont épinglés directement dans les Containerfiles.
Chaque action possède son image `oci-<verbe-nom>`, même lorsque plusieurs actions
utilisent le même outil. Les images du catalogue sont publiées par digest ;
SemVer identifie les tags Git et les GitHub Releases. Les images inchangées
conservent leur digest entre versions du catalogue.

## Utilisation

```yaml
jobs:
  build:
    strategy:
      matrix:
        include:
          - runner: ubuntu-26.04
            platform: linux/amd64
          - runner: ubuntu-26.04-arm
            platform: linux/arm64
    runs-on: ${{ matrix.runner }}
    steps:
      - uses: actions/checkout@11bd71901bbe5b1630ceea73d27597364c9af683
      - uses: tdesaules/github-actions/oci/build-image@0.1.0
        with:
          context: .
          containerfile: Containerfile
          image: ghcr.io/organisation/application
          version: 1.2.3
          platform: ${{ matrix.platform }}
          output: artifacts/image.oci.tar
```

Les dépôts Pantavisor ne sont pas modifiés. Voir la
[procédure de migration](docs/consumers.md).

## Publication

Dans **Actions → main → Run workflow**, sélectionner `main` et lancer : aucun
paramètre n'est nécessaire. Le workflow prépare la version, qualifie le catalogue
et publie les archives testées. Le tag poussé par l'App bot déclenche ensuite la
création de la GitHub Release. Voir [la procédure de publication](docs/bootstrap.md).

La maintenance (rescans, liens et Renovate) s'exécute automatiquement le lundi.

## Développement

```bash
task test-repository
task initialize-bootstrap             # architecture native du poste
task test-integration
task new-candidate-actions
```

Python 3.11+, Go 1.25+ et Task sont des outils de développement local. Go peut être
exécuté dans l'image de compilation épinglée, comme dans le workflow. Les actions
publiées ne nécessitent ni Go ni Task sur le runner consommateur. Le lanceur
Buildah utilise Python 3 fourni par les runners Ubuntu GitHub.

## Suite du catalogue

Le premier [lot `check`](docs/checks.md) ajoute cinq images spécialisées :
workflows GitHub, Containerfiles, Shell, YAML et TOML. Leur qualification est
en cours ; la release `0.1.0` couvre uniquement les actions OCI.

Le workflow intègre git-cliff, la préparation SemVer, le push atomique commit/tag
via GitHub App, la validation des signatures et la création des GitHub Releases.
La GitHub App est configurée et la release stable `0.1.0` a été publiée par ce
parcours. La maintenance inclut les rescans Grype et Lychee.
La configuration Renovate est fournie ; son application doit être activée.

Chaque contrôle `check` possède son exécutable et son image. Les configurations
TOML de la racine sont également contrôlées par le lint du dépôt.
