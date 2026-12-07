import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink } from '@angular/router';
import { repositoryCommands } from '../../explore/repository-navigation.service';

@Component({
  selector: 'cockpit-public-demo-repositories',
  imports: [RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <nav aria-label="Public Repos Of The Week">
      <h2>Public Repos Of The Week</h2>
      <ul>
        @for (example of examples; track example.repo) {
          <li>
            <a [routerLink]="example.commands">
              {{ example.name }} <span aria-hidden="true">→</span>
            </a>
            <p>{{ example.subject }}</p>
          </li>
        }
      </ul>
    </nav>
  `,
  styleUrl: './public-demo-repositories.component.scss',
})
export class PublicDemoRepositoriesComponent {
  protected readonly examples = [
    {
      name: 'CodeGrapher',
      repo: 'code-grapher/codegrapher',
      subject: 'Go code graphs',
    },
    {
      name: 'SpecsCore',
      repo: 'specscore/specscore',
      subject: 'Software specifications',
    },
    { name: 'Workbench', repo: 'sneat-dev/wb', subject: 'Developer CLI' },
    {
      name: 'DALgo',
      repo: 'dal-go/dalgo',
      subject: 'Database interfaces for Go',
    },
    {
      name: 'inGitDB',
      repo: 'ingitdb/ingitdb',
      subject: 'Git-backed database',
    },
  ].map((example) => {
    const [org, repo] = example.repo.split('/');
    return {
      ...example,
      commands: repositoryCommands({ host: 'github.com', org, repo }),
    };
  });
}
