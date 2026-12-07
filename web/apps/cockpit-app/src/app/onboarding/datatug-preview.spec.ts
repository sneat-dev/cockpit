import {
  buildDataTugPreview,
  findDataTugProjectFile,
} from './datatug-preview';

const SAMPLE_DATATUG_PROJECT = JSON.stringify({
  id: 'chinook-ops',
  title: 'Chinook Operations',
  access: 'private',
  environments: [{ id: 'prod' }, { id: 'staging' }, { id: 'local' }],
  dbModels: [
    { id: 'chinook', numberOf: { schemas: 1, tables: 11, views: 2 } },
  ],
  dataModels: {
    catalogBindings: [
      { environment: 'staging', catalog: 'chinook-stg', reference: 'chinook-v1' },
      { environment: 'prod', catalog: 'chinook-prod', reference: 'chinook-v1' },
    ],
  },
  databases: [
    {
      id: 'chinook-pg',
      title: 'Chinook PostgreSQL',
      dsn: 'postgres://admin:supersecret@db.internal/chinook',
      apiKey: 'dt-secret-key-999',
    },
  ],
  ownerEmail: 'pii-owner@example.com',
});

describe('DataTug read-only reality check preview (Effort 008 / IG-3)', () => {
  it('locates root and nested DataTug project descriptors deterministically', () => {
    expect(
      findDataTugProjectFile([
        'README.md',
        'demo-project-1/datatug-project.json',
      ]),
    ).toBe('demo-project-1/datatug-project.json');
    expect(
      findDataTugProjectFile(['datatug.json', 'nested/datatug-project.json']),
    ).toBe('datatug.json');
    expect(findDataTugProjectFile(['README.md', 'package.json'])).toBeUndefined();
  });

  it('extracts environments, db models, and catalog bindings while masking secrets and PII', () => {
    const preview = buildDataTugPreview(
      'datatug/datatug-demo-project',
      'demo-project-1/datatug-project.json',
      SAMPLE_DATATUG_PROJECT,
    );

    expect(preview.available).toBe(true);
    expect(preview.projectId).toBe('chinook-ops');
    expect(preview.title).toBe('Chinook Operations');
    expect(preview.environments).toEqual(['local', 'prod', 'staging']);
    expect(preview.dbModels).toEqual([
      { id: 'chinook', schemas: 1, tables: 11, views: 2 },
    ]);
    expect(preview.catalogBindings).toHaveLength(2);
    expect(preview.databases).toEqual([
      { id: 'chinook-pg', title: 'Chinook PostgreSQL' },
    ]);
    expect(preview.maskedFieldCount).toBe(3);
    expect(preview.securityBoundaryNote).toContain('secureread');

    // Negative privacy test: zero credentials, DSNs, or PII leak into serialized preview.
    const serialized = JSON.stringify(preview);
    for (const forbidden of [
      'supersecret',
      'postgres://',
      'dt-secret-key-999',
      'pii-owner@example.com',
    ]) {
      expect(serialized).not.toContain(forbidden);
    }
  });

  it('degrades cleanly when DataTug metadata is absent or invalid (I3)', () => {
    expect(buildDataTugPreview('acme/plain', 'datatug.json').available).toBe(
      false,
    );
    expect(
      buildDataTugPreview('acme/bad', 'datatug.json', '{not-json').available,
    ).toBe(false);
    expect(
      buildDataTugPreview('acme/arr', 'datatug.json', '[]').available,
    ).toBe(false);
  });
});
