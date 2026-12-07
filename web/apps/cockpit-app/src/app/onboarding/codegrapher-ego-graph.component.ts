import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  output,
} from '@angular/core';
import {
  CodeGrapherEgoNode,
  CodeGrapherPreview,
  buildCodeGrapherEgoGraph,
} from './codegrapher-preview';

@Component({
  selector: 'cockpit-codegrapher-ego-graph',
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './codegrapher-ego-graph.component.html',
  styleUrl: './codegrapher-ego-graph.component.scss',
})
export class CodeGrapherEgoGraphComponent {
  readonly preview = input.required<CodeGrapherPreview>();
  readonly activeFile = input<string | null>(null);
  readonly pinnedFile = input<string | null>(null);

  readonly fileToggled = output<string | null>();
  readonly fileFocused = output<string | null>();
  readonly symbolPicked = output<string>();

  protected readonly graph = computed(() =>
    buildCodeGrapherEgoGraph(this.preview(), this.activeFile()),
  );

  protected readonly rootNode = computed(() =>
    this.graph().nodes.find((n) => n.kind === 'root'),
  );

  protected readonly hotspotNodes = computed(() =>
    this.graph().nodes.filter((n) => n.kind === 'hotspot'),
  );

  protected readonly symbolNodes = computed(() =>
    this.graph().nodes.filter((n) => n.kind === 'symbol'),
  );

  protected onRootActivate(): void {
    this.fileToggled.emit(null);
  }

  protected onRootKeydown(event: KeyboardEvent): void {
    if (event.key === 'Enter' || event.key === ' ' || event.key === 'Escape') {
      event.preventDefault();
      this.fileToggled.emit(null);
    }
  }

  protected onHotspotClick(node: CodeGrapherEgoNode): void {
    if (!node.fullPath) return;
    this.fileToggled.emit(
      this.pinnedFile() === node.fullPath ? null : node.fullPath,
    );
  }

  protected onHotspotKeydown(
    event: KeyboardEvent,
    node: CodeGrapherEgoNode,
  ): void {
    if (event.key === 'Escape') {
      event.preventDefault();
      this.fileToggled.emit(null);
      return;
    }
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      this.onHotspotClick(node);
    }
  }

  protected onHotspotFocus(node: CodeGrapherEgoNode): void {
    if (node.fullPath) {
      this.fileFocused.emit(node.fullPath);
    }
  }

  protected onHotspotBlur(): void {
    this.fileFocused.emit(null);
  }

  protected onSymbolClick(node: CodeGrapherEgoNode): void {
    this.symbolPicked.emit(node.label.replace(/…$/, ''));
  }

  protected onSymbolKeydown(
    event: KeyboardEvent,
    node: CodeGrapherEgoNode,
  ): void {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      this.onSymbolClick(node);
    }
  }

  protected hotspotAriaLabel(node: CodeGrapherEgoNode): string {
    return `${node.fullPath ?? node.label}: ${node.symbolCount} symbols (${node.language ?? 'unknown'}). Activate to filter symbols.`;
  }
}
