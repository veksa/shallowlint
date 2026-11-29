Pod::Spec.new do |s|
  s.name = 'DemoPod'
  s.version = '1.0.0'
  s.source_files = 'ios/**/*.{h,m,swift}'
  s.exclude_files = 'ios/Internal/*.swift'
end
